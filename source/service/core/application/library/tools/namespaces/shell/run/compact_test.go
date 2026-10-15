package run

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"naokiagents/service/core/application/unit"
)

type commandExecutor func(context.Context, []string, string) (unit.Result, error)

func (f commandExecutor) Exec(ctx context.Context, argv []string, workdir string) (unit.Result, error) {
	return f(ctx, argv, workdir)
}

func TestFormatCommandOutput_TimeoutIsActionable(t *testing.T) {
	got := formatCommandOutput(unit.Result{ExitCode: -1}, 120, 120*time.Second, true)
	if !strings.HasPrefix(got, "exit: timeout after 120s (killed) — use shell_process_start for long builds/servers, then shell_process_logs\n") {
		t.Fatalf("first line = %q", strings.Split(got, "\n")[0])
	}
	if !strings.Contains(got, "ok: false") || !strings.Contains(got, "command failed — do not claim success") {
		t.Fatalf("timeout output lost failure semantics: %q", got)
	}
}

func TestRunCommand_ExitMinusOneReportsSignalKill(t *testing.T) {
	result, err := RunCommand(context.Background(), commandExecutor(func(context.Context, []string, string) (unit.Result, error) {
		return unit.Result{ExitCode: -1}, nil
	}), json.RawMessage(`{"command":"build"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(result.Content, "exit: killed by a signal (out of memory or stopped) · ") {
		t.Fatalf("output = %q", result.Content)
	}
}

func TestCommandTimedOut(t *testing.T) {
	cases := []struct {
		name        string
		deadlineHit bool
		exit        int
		elapsed     time.Duration
		want        bool
	}{
		{name: "deadline", deadlineHit: true, exit: -1, elapsed: time.Second, want: true},
		{name: "near timeout", exit: -1, elapsed: 59 * time.Second, want: true},
		{name: "signal early", exit: -1, elapsed: 5 * time.Second, want: false},
		{name: "non signal", exit: 1, elapsed: 60 * time.Second, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := commandTimedOut(tc.deadlineHit, tc.exit, 60, tc.elapsed); got != tc.want {
				t.Fatalf("commandTimedOut() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCompactCommandStream_StripsANSIAndProgressRedraws(t *testing.T) {
	got := compactCommandStream("\x1b[31mcompile\x1b[0m\nprogress 1%\rprogress 100%\n")
	if got != "compile\nprogress 100%" {
		t.Fatalf("compactCommandStream() = %q", got)
	}
}

func TestCompactCommandStream_PreservesCRLFLines(t *testing.T) {
	if got := compactCommandStream("first\r\nsecond\r\n"); got != "first\nsecond" {
		t.Fatalf("compactCommandStream() = %q", got)
	}
}

func TestCompactCommandStream_KeepsHeadAndTailAndCapsBytes(t *testing.T) {
	lines := make([]string, 121)
	for i := range lines {
		lines[i] = "line-" + string(rune('a'+i%26))
	}
	got := compactCommandStream(strings.Join(lines, "\n"))
	if !strings.Contains(got, "line-a") || !strings.Contains(got, "… 1 lines omitted …") || !strings.Contains(got, "line-q") {
		t.Fatalf("expected head, omission marker, and tail: %q", got)
	}

	capped := compactCommandStream(strings.Repeat("x", maxCommandOutputBytes+1))
	if len(capped) > maxCommandOutputBytes || !strings.Contains(capped, "output truncated at 8 KB") {
		t.Fatalf("cap = %d bytes, output %q", len(capped), capped)
	}
	utf8Capped := compactCommandStream(strings.Repeat("é", maxCommandOutputBytes))
	if len(utf8Capped) > maxCommandOutputBytes || !utf8.ValidString(utf8Capped) {
		t.Fatalf("UTF-8 cap is invalid: bytes=%d valid=%v", len(utf8Capped), utf8.ValidString(utf8Capped))
	}
}

func TestParseOutput(t *testing.T) {
	cases := []struct {
		name     string
		content  string
		ok       bool
		exit     int
		timedOut bool
		matched  bool
	}{
		{name: "success", content: "exit: 0 · 3.4s\nok: true", ok: true, matched: true},
		{name: "failure", content: "exit: 2 · 12.1s\nok: false", exit: 2, matched: true},
		{name: "timeout", content: "exit: timeout after 120s (killed)\nok: false", exit: -1, timedOut: true, matched: true},
		{name: "other output", content: `{"ok":false}`, matched: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ok, exit, timedOut, matched := ParseOutput(tc.content)
			if ok != tc.ok || exit != tc.exit || timedOut != tc.timedOut || matched != tc.matched {
				t.Fatalf("ParseOutput() = (%v, %d, %v, %v)", ok, exit, timedOut, matched)
			}
		})
	}
}

// The transport to the unit can time out before the tool's own deadline and
// returns only a wrapped string; the agent must still be told it was a timeout.
func TestRunCommand_TransportDeadlineReportsTimeout(t *testing.T) {
	result, err := RunCommand(context.Background(), commandExecutor(func(context.Context, []string, string) (unit.Result, error) {
		return unit.Result{}, errors.New(`Exec: UNAVAILABLE: Post "http://10.0.0.2:9090/exec": context deadline exceeded`)
	}), json.RawMessage(`{"command":"npm run build","timeout_seconds":20}`))
	if err != nil {
		t.Fatalf("err = %v, want a timeout result", err)
	}
	if !strings.HasPrefix(result.Content, "exit: timeout after 20s (killed)") {
		t.Fatalf("output = %q", result.Content)
	}
}
