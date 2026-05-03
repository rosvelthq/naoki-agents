package tools_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/service/core/application/usecases/tickets/execution/tools"
	"naokiagents/service/core/ports/output"
)

// TestReadFile_HappyPath wires Exec to a stub that returns canned
// content and verifies the dispatcher hands it back unchanged.
func TestReadFile_HappyPath(t *testing.T) {
	rt := &fakeRuntime{exec: func(_ string, cmd []string) (output.ExecResult, error) {
		if got := strings.Join(cmd, " "); !strings.HasPrefix(got, "cat -- /workspace/") {
			t.Errorf("cmd = %q, want cat -- /workspace/...", got)
		}
		return output.ExecResult{ExitCode: 0, Stdout: "hello"}, nil
	}}
	d := tools.NewDispatcher(rt, []tools.WorkspaceBinding{{Name: "ws", ContainerID: "c-1"}})
	res, err := d.Dispatch(context.Background(), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`{"workspace":"ws","path":"foo.txt"}`),
	})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if res.Content != "hello" {
		t.Errorf("Content = %q, want hello", res.Content)
	}
}

// TestWriteFile_BytesWritten parses the JSON response and verifies the
// command path: base64-encoded content is forwarded as the second
// positional arg to sh -c.
func TestWriteFile_BytesWritten(t *testing.T) {
	want := "hello world"
	rt := &fakeRuntime{exec: func(_ string, cmd []string) (output.ExecResult, error) {
		if cmd[0] != "sh" || cmd[1] != "-c" {
			t.Errorf("cmd[0:2] = %v, want sh -c", cmd[:2])
		}
		// Last arg is the base64 payload — decode and confirm.
		raw, err := base64.StdEncoding.DecodeString(cmd[len(cmd)-1])
		if err != nil {
			t.Fatalf("decode b64: %v", err)
		}
		if string(raw) != want {
			t.Errorf("decoded payload = %q, want %q", raw, want)
		}
		return output.ExecResult{ExitCode: 0, Stdout: "11\n"}, nil
	}}
	d := tools.NewDispatcher(rt, []tools.WorkspaceBinding{{Name: "ws", ContainerID: "c-1"}})
	args, _ := json.Marshal(map[string]string{"workspace": "ws", "path": "out.txt", "content": want})
	res, err := d.Dispatch(context.Background(), output.LLMToolCall{
		Name:      "write_file",
		Arguments: args,
	})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	var got struct {
		BytesWritten string `json:"bytes_written"`
	}
	if err := json.Unmarshal([]byte(res.Content), &got); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if got.BytesWritten != "11" {
		t.Errorf("bytes_written = %q, want 11", got.BytesWritten)
	}
}

// TestRun_DefaultTimeoutAndCommand confirms run wraps the command in
// timeout + sh -c with the default 60s when none is supplied.
func TestRun_DefaultTimeoutAndCommand(t *testing.T) {
	rt := &fakeRuntime{exec: func(_ string, cmd []string) (output.ExecResult, error) {
		if cmd[0] != "timeout" || cmd[1] != "--signal=KILL" || cmd[2] != "60" {
			t.Errorf("cmd[0:3] = %v, want timeout --signal=KILL 60", cmd[:3])
		}
		if cmd[3] != "sh" || cmd[4] != "-c" || cmd[5] != "echo hi" {
			t.Errorf("cmd[3:6] = %v, want sh -c 'echo hi'", cmd[3:6])
		}
		return output.ExecResult{ExitCode: 0, Stdout: "hi\n"}, nil
	}}
	d := tools.NewDispatcher(rt, []tools.WorkspaceBinding{{Name: "ws", ContainerID: "c-1"}})
	res, err := d.Dispatch(context.Background(), output.LLMToolCall{
		Name:      "run",
		Arguments: json.RawMessage(`{"workspace":"ws","command":"echo hi"}`),
	})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if !strings.Contains(res.Content, `"exit":0`) {
		t.Errorf("Content = %q", res.Content)
	}
}

// TestRun_TimeoutClampsToMax — values > runMaxTimeoutSeconds are
// clamped, never passed through.
func TestRun_TimeoutClampsToMax(t *testing.T) {
	rt := &fakeRuntime{exec: func(_ string, cmd []string) (output.ExecResult, error) {
		if cmd[2] != "300" {
			t.Errorf("clamped timeout = %s, want 300", cmd[2])
		}
		return output.ExecResult{ExitCode: 0}, nil
	}}
	d := tools.NewDispatcher(rt, []tools.WorkspaceBinding{{Name: "ws", ContainerID: "c-1"}})
	_, err := d.Dispatch(context.Background(), output.LLMToolCall{
		Name:      "run",
		Arguments: json.RawMessage(`{"workspace":"ws","command":"echo","timeout_seconds":9999}`),
	})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
}

// TestGitStatus_Porcelain wires the standard porcelain output.
func TestGitStatus_Porcelain(t *testing.T) {
	rt := &fakeRuntime{exec: func(_ string, cmd []string) (output.ExecResult, error) {
		if got := strings.Join(cmd, " "); got != "git -C /workspace status --porcelain" {
			t.Errorf("cmd = %q", got)
		}
		return output.ExecResult{ExitCode: 0, Stdout: " M README.md\n"}, nil
	}}
	d := tools.NewDispatcher(rt, []tools.WorkspaceBinding{{Name: "ws", ContainerID: "c-1"}})
	res, err := d.Dispatch(context.Background(), output.LLMToolCall{
		Name:      "git_status",
		Arguments: json.RawMessage(`{"workspace":"ws"}`),
	})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if !strings.Contains(res.Content, "README.md") {
		t.Errorf("Content = %q", res.Content)
	}
}

// TestGitDiff_DefaultRefAndExplicitRef covers both branches of git_diff.
func TestGitDiff_DefaultRefAndExplicitRef(t *testing.T) {
	cases := []struct {
		args    string
		wantCmd string
	}{
		{`{"workspace":"ws"}`, "git -C /workspace diff"},
		{`{"workspace":"ws","ref":"abc"}`, "git -C /workspace diff abc"},
	}
	for _, c := range cases {
		rt := &fakeRuntime{exec: func(_ string, cmd []string) (output.ExecResult, error) {
			if got := strings.Join(cmd, " "); got != c.wantCmd {
				t.Errorf("args=%s cmd = %q, want %q", c.args, got, c.wantCmd)
			}
			return output.ExecResult{ExitCode: 0, Stdout: "diff\n"}, nil
		}}
		d := tools.NewDispatcher(rt, []tools.WorkspaceBinding{{Name: "ws", ContainerID: "c-1"}})
		_, err := d.Dispatch(context.Background(), output.LLMToolCall{
			Name:      "git_diff",
			Arguments: json.RawMessage(c.args),
		})
		if err != nil {
			t.Fatalf("unexpected: %v", err)
		}
	}
}

// TestGrep_NoMatchesReturnsEmpty: rg's exit 1 with empty stderr means
// "no matches" — surface as Result{Content: ""}, not an error.
func TestGrep_NoMatchesReturnsEmpty(t *testing.T) {
	rt := &fakeRuntime{exec: func(_ string, _ []string) (output.ExecResult, error) {
		return output.ExecResult{ExitCode: 1, Stdout: "", Stderr: ""}, nil
	}}
	d := tools.NewDispatcher(rt, []tools.WorkspaceBinding{{Name: "ws", ContainerID: "c-1"}})
	res, err := d.Dispatch(context.Background(), output.LLMToolCall{
		Name:      "grep",
		Arguments: json.RawMessage(`{"workspace":"ws","pattern":"foo"}`),
	})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if res.Content != "" {
		t.Errorf("Content = %q, want empty", res.Content)
	}
}

// TestSchemas_AllValidJSON validates every schema body parses as JSON
// (a cheap stand-in for "is valid JSON Schema draft-07" — full
// validation would pull in a schema validator dep).
func TestSchemas_AllValidJSON(t *testing.T) {
	for _, s := range tools.Schemas() {
		var any map[string]any
		if err := json.Unmarshal(s.Schema, &any); err != nil {
			t.Errorf("tool %q schema not valid JSON: %v", s.Name, err)
		}
		if s.Name == "" {
			t.Errorf("tool with empty name in catalog: %+v", s)
		}
	}
}
