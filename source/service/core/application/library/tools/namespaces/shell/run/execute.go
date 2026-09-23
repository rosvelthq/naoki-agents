package run

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"time"

	"naokiagents/service/core/application/library/tools/internal/core"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, RunCommand)
}

func RunCommand(ctx context.Context, env unit.Executor, raw json.RawMessage) (core.Result, error) {
	var a struct {
		Command        string `json:"command"`
		TimeoutSeconds int    `json:"timeout_seconds"`
	}
	if err := core.DecodeArgs(raw, &a); err != nil {
		return core.Feedback("%v", err)
	}
	if strings.TrimSpace(a.Command) == "" {
		return core.Feedback("%s: empty command", Name)
	}
	timeout := a.TimeoutSeconds
	if timeout <= 0 {
		timeout = defaultTimeoutSeconds
	}
	if timeout > maxTimeoutSeconds {
		timeout = maxTimeoutSeconds
	}
	ctxTimeout, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
	defer cancel()

	var (
		res     unit.Result
		err     error
		lastErr error
	)
	for _, candidate := range shellCandidates() {
		res, err = env.Exec(ctxTimeout, candidate.command(a.Command), core.WorkspacePath)
		if err != nil {
			lastErr = err
			continue
		}
		if shellBinaryMissing(res, candidate.name) {
			continue
		}
		lastErr = nil
		break
	}
	if lastErr != nil {
		return core.Result{}, fmt.Errorf("%s: %w", Name, lastErr)
	}
	ok := !CommandLooksFailed(res.ExitCode, res.Stdout, res.Stderr)
	payload := struct {
		OK     bool   `json:"ok"`
		Exit   int    `json:"exit"`
		Stdout string `json:"stdout"`
		Stderr string `json:"stderr"`
		Note   string `json:"note,omitempty"`
	}{
		OK:     ok,
		Exit:   res.ExitCode,
		Stdout: res.Stdout,
		Stderr: res.Stderr,
	}
	if !ok {
		payload.Note = "command failed — do not claim success; inspect exit/stderr"
	}
	out, _ := json.Marshal(payload)
	return core.Result{Content: string(out)}, nil
}

// CommandLooksFailed reports process failure from exit code or common bind/start errors
// even when a wrapper script exits 0 after printing a banner.
func CommandLooksFailed(exit int, stdout, stderr string) bool {
	if exit != 0 {
		return true
	}
	combined := strings.ToLower(stdout + "\n" + stderr)
	for _, marker := range []string{
		"eaddrinuse",
		"address already in use",
		"failed to start server",
		"error: listen",
		"bind: address already in use",
		"port is already allocated",
	} {
		if strings.Contains(combined, marker) {
			return true
		}
	}
	return false
}

type shellCandidate struct {
	name    string
	command func(raw string) []string
}

func shellCandidates() []shellCandidate {
	if runtime.GOOS == "windows" {
		return []shellCandidate{
			{name: "cmd", command: func(raw string) []string { return []string{"cmd", "/C", raw} }},
			{name: "powershell", command: func(raw string) []string {
				return []string{"powershell", "-NoProfile", "-NonInteractive", "-Command", raw}
			}},
			{name: "sh", command: func(raw string) []string { return []string{"sh", "-c", raw} }},
		}
	}
	return []shellCandidate{
		{name: "sh", command: func(raw string) []string { return []string{"sh", "-c", raw} }},
		{name: "bash", command: func(raw string) []string { return []string{"bash", "-lc", raw} }},
		{name: "cmd", command: func(raw string) []string { return []string{"cmd", "/C", raw} }},
	}
}

func shellBinaryMissing(res unit.Result, shell string) bool {
	if res.ExitCode == 0 {
		return false
	}
	combined := strings.ToLower(strings.TrimSpace(res.Stdout + "\n" + res.Stderr))
	if combined == "" {
		return false
	}
	if !strings.Contains(combined, strings.ToLower(shell)) {
		return false
	}
	return strings.Contains(combined, "not found") ||
		strings.Contains(combined, "no such file") ||
		strings.Contains(combined, "is not recognized as an internal or external command") ||
		strings.Contains(combined, "executable file not found")
}
