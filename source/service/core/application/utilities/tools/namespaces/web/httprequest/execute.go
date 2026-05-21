package httprequest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/utilities/tools/internal/core"
	"naokiagents/service/core/domain/web/safenet"
	"naokiagents/service/core/ports/output"
)

const httpResponseLimit = 100 * 1024

const containerBodyPath = "/tmp/.naoki_http_body"

// POSIX: pick the first HTTP client available in PATH (method gates wget).
const posixDetectScript = `
m="$1"
if command -v curl >/dev/null 2>&1; then echo curl; exit 0; fi
if command -v curl.exe >/dev/null 2>&1; then echo curl.exe; exit 0; fi
if command -v wget >/dev/null 2>&1; then
  case "$m" in GET|HEAD|POST) echo wget; exit 0;; esac
fi
if command -v powershell >/dev/null 2>&1; then echo powershell; exit 0; fi
exit 1
`

// Windows cmd: same priority without relying on POSIX sh.
const windowsDetectBatch = `
if where curl.exe >nul 2>&1 (echo curl.exe& exit /b 0)
if where curl >nul 2>&1 (echo curl& exit /b 0)
if where powershell >nul 2>&1 (echo powershell& exit /b 0)
exit /b 1
`

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, Run)
}

func Run(ctx context.Context, rt output.ContainerRuntime, containerID string, raw json.RawMessage) (core.Result, error) {
	var a struct {
		Method         string            `json:"method"`
		URL            string            `json:"url"`
		Body           string            `json:"body"`
		Headers        map[string]string `json:"headers"`
		TimeoutSeconds int               `json:"timeout_seconds"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	method := strings.ToUpper(strings.TrimSpace(a.Method))
	if method == "" {
		return core.Feedback("%s: missing required `method` argument", Name)
	}
	if strings.TrimSpace(a.URL) == "" {
		return core.Feedback("%s: missing required `url` argument", Name)
	}
	if err := safenet.CheckRequestURL(ctx, a.URL); err != nil {
		if errors.Is(err, safenet.ErrBlockedHost) {
			return core.Feedback("%s: request to localhost/private network is blocked", Name)
		}
		return core.Feedback("%s: %v", Name, err)
	}

	timeout := a.TimeoutSeconds
	if timeout <= 0 {
		timeout = defaultTimeoutSeconds
	}
	if timeout > maxTimeoutSeconds {
		timeout = maxTimeoutSeconds
	}

	bodyPath, cleanup, err := stageBody(ctx, rt, containerID, a.Body)
	if err != nil {
		return core.Result{}, fmt.Errorf("%s: stage body: %w", Name, err)
	}
	if cleanup != nil {
		defer cleanup()
	}

	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
	defer cancel()

	client, err := detectHTTPClient(ctx, rt, containerID, method)
	if err != nil {
		return core.Feedback("%s: %v", Name, err)
	}
	if client == "" {
		return core.Feedback("%s: no HTTP client (curl, wget, curl.exe, powershell) in environment PATH", Name)
	}

	cmd, ok := buildHTTPCommand(client, method, a.URL, a.Headers, bodyPath, timeout)
	if !ok {
		return core.Feedback("%s: %s cannot perform %s requests", Name, client, method)
	}

	res, err := rt.Exec(ctx, containerID, cmd, core.WorkspacePath)
	if err != nil {
		return core.Result{}, fmt.Errorf("%s: %w", Name, err)
	}
	if res.ExitCode != 0 {
		msg := strings.TrimSpace(res.Stderr)
		if msg == "" {
			msg = strings.TrimSpace(res.Stdout)
		}
		return core.Feedback("%s: %s exit %d: %s", Name, client, res.ExitCode, msg)
	}

	content := formatResponse(client, res.Stdout, res.Stderr)
	return core.Result{Content: truncateResponse(content)}, nil
}

func detectHTTPClient(ctx context.Context, rt output.ContainerRuntime, containerID, method string) (string, error) {
	probes := [][]string{
		{"/bin/sh", "-c", posixDetectScript, "sh", method},
		{"sh", "-c", posixDetectScript, "sh", method},
		{"cmd", "/C", windowsDetectBatch},
	}
	for _, cmd := range probes {
		res, err := rt.Exec(ctx, containerID, cmd, core.WorkspacePath)
		if err != nil {
			continue
		}
		if res.ExitCode != 0 {
			continue
		}
		if name := strings.TrimSpace(res.Stdout); name != "" {
			return name, nil
		}
	}
	return "", nil
}

func buildHTTPCommand(client, method, url string, headers map[string]string, bodyPath string, timeout int) ([]string, bool) {
	maxTime := strconv.Itoa(timeout)
	switch client {
	case "curl", "curl.exe":
		return buildCurl(client, method, url, headers, bodyPath, maxTime), true
	case "wget":
		cmd := buildWget(method, url, headers, bodyPath, maxTime)
		return cmd, cmd != nil
	case "powershell":
		return buildPowerShell(method, url, headers, bodyPath, timeout), true
	default:
		return nil, false
	}
}

func stageBody(ctx context.Context, rt output.ContainerRuntime, containerID, body string) (path string, cleanup func(), err error) {
	if strings.TrimSpace(body) == "" {
		return "", nil, nil
	}
	tmp, err := os.CreateTemp("", "tool-http-*")
	if err != nil {
		return "", nil, err
	}
	hostPath := tmp.Name()
	if _, err := tmp.WriteString(body); err != nil {
		tmp.Close()
		os.Remove(hostPath)
		return "", nil, err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(hostPath)
		return "", nil, err
	}
	if err := rt.CopyTo(ctx, containerID, hostPath, containerBodyPath); err != nil {
		os.Remove(hostPath)
		return "", nil, err
	}
	os.Remove(hostPath)
	return containerBodyPath, func() {
		_, _ = rt.Exec(context.Background(), containerID,
			[]string{"rm", "-f", containerBodyPath}, core.WorkspacePath)
	}, nil
}

func buildCurl(bin, method, url string, headers map[string]string, bodyPath, maxTime string) []string {
	args := []string{bin, "-sS", "-i", "-X", method, "--max-time", maxTime}
	for k, v := range headers {
		args = append(args, "-H", k+": "+v)
	}
	if bodyPath != "" {
		args = append(args, "--data-binary", "@"+bodyPath)
	}
	args = append(args, url)
	return args
}

func buildWget(method, url string, headers map[string]string, bodyPath, maxTime string) []string {
	switch method {
	case "GET", "HEAD":
	case "POST":
		if bodyPath == "" {
			return nil
		}
	default:
		return nil
	}
	args := []string{"wget", "-S", "-O", "-", "--timeout=" + maxTime}
	if method == "POST" {
		args = append(args, "--method=POST", "--body-file="+bodyPath)
	}
	for k, v := range headers {
		args = append(args, "--header="+k+": "+v)
	}
	args = append(args, url)
	return args
}

func buildPowerShell(method, url string, headers map[string]string, bodyPath string, timeout int) []string {
	var b strings.Builder
	b.WriteString("$ErrorActionPreference='Stop';")
	fmt.Fprintf(&b, "$uri='%s';", escapePowerShellSingleQuoted(url))
	fmt.Fprintf(&b, "$method='%s';", escapePowerShellSingleQuoted(method))
	fmt.Fprintf(&b, "$timeout=%d;", timeout)
	if len(headers) > 0 {
		b.WriteString("$headers=@{")
		first := true
		for k, v := range headers {
			if !first {
				b.WriteByte(';')
			}
			first = false
			fmt.Fprintf(&b, "%s='%s'", escapePowerShellSingleQuoted(k), escapePowerShellSingleQuoted(v))
		}
		b.WriteString("};")
	} else {
		b.WriteString("$headers=@{};")
	}
	if bodyPath != "" {
		fmt.Fprintf(&b, "$body=Get-Content -Raw -LiteralPath '%s';", escapePowerShellSingleQuoted(bodyPath))
		b.WriteString("$r=Invoke-WebRequest -Uri $uri -Method $method -Headers $headers -Body $body -TimeoutSec $timeout -UseBasicParsing;")
	} else {
		b.WriteString("$r=Invoke-WebRequest -Uri $uri -Method $method -Headers $headers -TimeoutSec $timeout -UseBasicParsing;")
	}
	b.WriteString(`Write-Output ("Status: {0} {1}" -f $r.StatusCode,$r.StatusDescription);`)
	b.WriteString(`$r.Headers.GetEnumerator() | ForEach-Object { Write-Output ("{0}: {1}" -f $_.Key, $_.Value) };`)
	b.WriteString(`Write-Output ""; Write-Output $r.Content;`)
	return []string{"powershell", "-NoProfile", "-NonInteractive", "-Command", b.String()}
}

func escapePowerShellSingleQuoted(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

func formatResponse(client, stdout, stderr string) string {
	switch client {
	case "curl", "curl.exe":
		return formatCurlCombined(stdout)
	case "wget":
		return formatWgetCombined(stdout, stderr)
	default:
		return strings.TrimSpace(stdout)
	}
}

func formatCurlCombined(out string) string {
	out = strings.TrimSpace(out)
	if out == "" {
		return ""
	}
	sep := "\r\n\r\n"
	if !strings.Contains(out, sep) {
		sep = "\n\n"
	}
	parts := strings.SplitN(out, sep, 2)
	headerBlock := parts[0]
	body := ""
	if len(parts) > 1 {
		body = parts[1]
	}
	lines := strings.Split(headerBlock, "\n")
	var b strings.Builder
	if len(lines) > 0 {
		statusLine := strings.TrimSpace(strings.TrimRight(lines[0], "\r"))
		if strings.HasPrefix(statusLine, "HTTP/") {
			fields := strings.Fields(statusLine)
			if len(fields) >= 2 {
				code := fields[1]
				text := strings.Join(fields[2:], " ")
				if text != "" {
					fmt.Fprintf(&b, "Status: %s %s\n", code, text)
				} else {
					fmt.Fprintf(&b, "Status: %s\n", code)
				}
			}
		}
		for _, line := range lines[1:] {
			line = strings.TrimRight(line, "\r")
			if strings.TrimSpace(line) == "" {
				continue
			}
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	b.WriteByte('\n')
	b.WriteString(body)
	return b.String()
}

func formatWgetCombined(stdout, stderr string) string {
	var b strings.Builder
	for _, line := range strings.Split(stderr, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "HTTP/") {
			fields := strings.Fields(line)
			if len(fields) >= 3 {
				fmt.Fprintf(&b, "Status: %s %s\n", fields[1], strings.Join(fields[2:], " "))
			}
		} else if strings.Contains(line, ":") && !strings.HasPrefix(line, "Length:") {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	if b.Len() > 0 {
		b.WriteByte('\n')
	}
	b.WriteString(stdout)
	return b.String()
}

func truncateResponse(s string) string {
	if len(s) <= httpResponseLimit {
		return s
	}
	return s[:httpResponseLimit] + "\n\n... (response truncated)"
}
