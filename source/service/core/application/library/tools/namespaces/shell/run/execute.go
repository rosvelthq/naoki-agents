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

	// Try the next shell only when this one does not exist in the guest. Any other
	// outcome — the command failing, a timeout — is the answer: falling through used
	// to replace the real error with "exec: cmd: executable file not found".
	var (
		res   unit.Result
		err   error
		first *shellAttempt
	)
	for _, candidate := range shellCandidates() {
		res, err = env.Exec(ctxTimeout, candidate.command(a.Command), core.WorkspacePath)
		missing := (err != nil && shellErrMissing(err, candidate.name)) || (err == nil && shellBinaryMissing(res, candidate.name))
		if first == nil {
			first = &shellAttempt{res: res, err: err}
		}
		if !missing {
			break
		}
		res, err = first.res, first.err
	}
	if err != nil {
		return core.Result{}, fmt.Errorf("%s: %w", Name, err)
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
	}
}

type shellAttempt struct {
	res unit.Result
	err error
}

func shellBinaryMissing(res unit.Result, shell string) bool {
	if res.ExitCode != 126 && res.ExitCode != 127 {
		return false
	}
	return mentionsMissingShell(res.Stdout+"\n"+res.Stderr, shell)
}

// shellErrMissing: the exec transport itself reports the shell binary absent
// (e.g. nkpod: exec: "bash": executable file not found in $PATH).
func shellErrMissing(err error, shell string) bool {
	return mentionsMissingShell(err.Error(), shell)
}

// mentionsMissingShell matches the shell itself being absent — not a command run
// by that shell ("sh: curl: not found" means sh exists).
func mentionsMissingShell(text, shell string) bool {
	text = strings.ToLower(text)
	shell = strings.ToLower(shell)
	for _, marker := range []string{
		`exec: "` + shell + `": executable file not found`,
		`"` + shell + `": executable file not found`,
		"/bin/" + shell + ": no such file",
		"'" + shell + "' is not recognized as an internal or external command",
	} {
		if strings.Contains(text, marker) {
			return true
		}
	}
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) == shell+": not found" {
			return true
		}
	}
	return false
}
