package run

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime"
	"strings"
	"time"

	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/utilities/tools/internal/core"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	return core.ExecuteWorkspace(ctx, t.host, Name, call, RunCommand)
}

func RunCommand(ctx context.Context, rt output.ContainerRuntime, containerID string, raw json.RawMessage) (core.Result, error) {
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
		res     output.ExecResult
		err     error
		lastErr error
	)
	for _, candidate := range shellCandidates() {
		res, err = rt.Exec(ctxTimeout, containerID, candidate.command(a.Command), core.WorkspacePath)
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
	out, _ := json.Marshal(struct {
		Exit   int    `json:"exit"`
		Stdout string `json:"stdout"`
		Stderr string `json:"stderr"`
	}{Exit: res.ExitCode, Stdout: res.Stdout, Stderr: res.Stderr})
	return core.Result{Content: string(out)}, nil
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

func shellBinaryMissing(res output.ExecResult, shell string) bool {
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
