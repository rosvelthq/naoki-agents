package run

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"naokiagents/service/core/application/library/tools/internal/core"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/ports/output"
)

func (t *Tool) Execute(ctx context.Context, call output.LLMToolCall) (agentloopsvc.ToolOutput, error) {
	note := core.WaitForSetup(ctx, t.host)
	out, err := core.ExecuteWorkspace(ctx, t.host, Name, call, RunCommand)
	out.Content = core.WithSetupNote(out.Content, note)
	return out, err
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
	started := time.Now()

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
		// The transport to the unit can hit its own deadline first and comes back
		// as a wrapped string ("…: context deadline exceeded"); it is the same
		// timeout for the agent, which must not retry the same command blindly.
		if errors.Is(ctxTimeout.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) ||
			strings.Contains(err.Error(), context.DeadlineExceeded.Error()) {
			return core.Result{Content: formatCommandOutput(res, timeout, time.Since(started), true)}, nil
		}
		return core.Result{}, fmt.Errorf("%s: %w", Name, err)
	}
	timedOut := commandTimedOut(errors.Is(ctxTimeout.Err(), context.DeadlineExceeded), res.ExitCode, timeout, time.Since(started))
	return core.Result{Content: formatCommandOutput(res, timeout, time.Since(started), timedOut)}, nil
}

const (
	maxCommandOutputLines = 120
	maxCommandOutputBytes = 8 * 1024
)

func formatCommandOutput(res unit.Result, timeout int, elapsed time.Duration, timedOut bool) string {
	stdout := compactCommandStream(res.Stdout)
	stderr := compactCommandStream(res.Stderr)
	ok := !timedOut && !CommandLooksFailed(res.ExitCode, stdout, stderr)

	var b strings.Builder
	if timedOut {
		fmt.Fprintf(&b, "exit: timeout after %ss (killed) — use shell_process_start for long builds/servers, then shell_process_logs\n", strconv.Itoa(timeout))
	} else if res.ExitCode == -1 {
		fmt.Fprintf(&b, "exit: killed by a signal (out of memory or stopped) · %.1fs\n", elapsed.Seconds())
	} else {
		fmt.Fprintf(&b, "exit: %d · %.1fs\n", res.ExitCode, elapsed.Seconds())
	}
	fmt.Fprintf(&b, "ok: %t\nstdout:\n%s\nstderr:\n%s", ok, stdout, stderr)
	if !ok {
		b.WriteString("\nnote: command failed — do not claim success; inspect exit/stderr")
	}
	return b.String()
}

func commandTimedOut(deadlineHit bool, exit, timeout int, elapsed time.Duration) bool {
	if deadlineHit {
		return true
	}
	if exit != -1 {
		return false
	}
	threshold := time.Duration(timeout)*time.Second - time.Second
	return elapsed >= threshold
}

func compactCommandStream(raw string) string {
	lines := commandOutputLines(stripTerminalControl(raw))
	if len(lines) > maxCommandOutputLines {
		omitted := len(lines) - 120
		out := make([]string, 0, 121)
		out = append(out, lines[:20]...)
		out = append(out, fmt.Sprintf("… %d lines omitted …", omitted))
		out = append(out, lines[len(lines)-100:]...)
		lines = out
	}
	return capCommandOutput(strings.Join(lines, "\n"))
}

func commandOutputLines(s string) []string {
	s = strings.TrimSuffix(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

func capCommandOutput(s string) string {
	if len(s) <= maxCommandOutputBytes {
		return s
	}
	const marker = "\n… output truncated at 8 KB …\n"
	available := maxCommandOutputBytes - len(marker)
	head := available / 2
	tail := available - head
	return utf8Prefix(s, head) + marker + utf8Suffix(s, tail)
}

func utf8Prefix(s string, max int) string {
	if max >= len(s) {
		return s
	}
	for max > 0 && !utf8.RuneStart(s[max]) {
		max--
	}
	return s[:max]
}

func utf8Suffix(s string, max int) string {
	if max >= len(s) {
		return s
	}
	start := len(s) - max
	for start < len(s) && !utf8.RuneStart(s[start]) {
		start++
	}
	return s[start:]
}

// stripTerminalControl removes ANSI escape sequences and resolves carriage
// returns as terminal redraws, retaining the last state of each progress line.
func stripTerminalControl(s string) string {
	var out, line strings.Builder
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			i = skipEscapeSequence(s, i)
			continue
		}
		switch s[i] {
		case '\r':
			if i+1 < len(s) && s[i+1] == '\n' {
				out.WriteString(line.String())
				out.WriteByte('\n')
				line.Reset()
				i += 2
				continue
			}
			line.Reset()
		case '\n':
			out.WriteString(line.String())
			out.WriteByte('\n')
			line.Reset()
		default:
			line.WriteByte(s[i])
		}
		i++
	}
	out.WriteString(line.String())
	return out.String()
}

func skipEscapeSequence(s string, i int) int {
	if i+1 >= len(s) {
		return len(s)
	}
	switch s[i+1] {
	case '[': // CSI: ESC [ parameters final-byte
		i += 2
		for i < len(s) {
			if s[i] >= 0x40 && s[i] <= 0x7e {
				return i + 1
			}
			i++
		}
		return i
	case ']': // OSC: ESC ] ... BEL or ESC \
		i += 2
		for i < len(s) {
			if s[i] == '\a' {
				return i + 1
			}
			if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '\\' {
				return i + 2
			}
			i++
		}
		return i
	default:
		return i + 2
	}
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
