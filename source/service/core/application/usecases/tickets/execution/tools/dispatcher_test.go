package tools_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/tickets/execution/tools"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

// fakeRuntime is a minimal in-test [output.ContainerRuntime] — only
// Exec is exercised by tools tests; the rest panic so a misuse is
// noisy.
type fakeRuntime struct {
	exec func(id string, cmd []string) (output.ExecResult, error)
}

func (f *fakeRuntime) Exec(_ context.Context, id string, cmd []string, _ string) (output.ExecResult, error) {
	return f.exec(id, cmd)
}
func (*fakeRuntime) Create(context.Context, output.ContainerConfig) (string, error) {
	panic("unused")
}
func (*fakeRuntime) Start(context.Context, string) error                    { panic("unused") }
func (*fakeRuntime) Stop(context.Context, string, time.Duration) error      { panic("unused") }
func (*fakeRuntime) Remove(context.Context, string) error                   { panic("unused") }
func (*fakeRuntime) CopyTo(context.Context, string, string, string) error   { panic("unused") }
func (*fakeRuntime) CopyFrom(context.Context, string, string, string) error { panic("unused") }
func (*fakeRuntime) Logs(context.Context, string) (io.ReadCloser, io.ReadCloser, error) {
	panic("unused")
}
func (*fakeRuntime) List(context.Context, map[string]string) ([]output.ContainerInfo, error) {
	panic("unused")
}

// TestDispatch_UnknownTool returns structured feedback rather than a
// Go error — the model must be able to recover.
func TestDispatch_UnknownTool(t *testing.T) {
	d := tools.NewDispatcher(nil, []tools.WorkspaceBinding{{Name: "ws", ContainerID: "c-1"}})
	res, err := d.Dispatch(context.Background(), output.LLMToolCall{Name: "no_such_tool"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res.Content, "unknown tool") {
		t.Errorf("Content = %q", res.Content)
	}
	if res.Abort {
		t.Error("Abort = true, want false for unknown tool")
	}
}

// TestDispatch_BadArgs returns structured feedback when arguments fail
// to decode.
func TestDispatch_BadArgs(t *testing.T) {
	d := tools.NewDispatcher(nil, []tools.WorkspaceBinding{{Name: "ws", ContainerID: "c-1"}})
	res, err := d.Dispatch(context.Background(), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`not-json`),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res.Content, "invalid arguments") {
		t.Errorf("Content = %q", res.Content)
	}
}

// TestDispatch_VirtualDone returns Abort=true with the Done stop
// reason; no runtime call is made.
func TestDispatch_VirtualDone(t *testing.T) {
	d := tools.NewDispatcher(nil, []tools.WorkspaceBinding{{Name: "ws", ContainerID: "c-1"}})
	res, err := d.Dispatch(context.Background(), output.LLMToolCall{
		Name:      "done",
		Arguments: json.RawMessage(`{"summary":"all good"}`),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.Abort || res.Stop != ticketexecution.StoppedReasonDone {
		t.Errorf("Result = %+v", res)
	}
}

// TestDispatch_VirtualGiveUp parallel to Done.
func TestDispatch_VirtualGiveUp(t *testing.T) {
	d := tools.NewDispatcher(nil, []tools.WorkspaceBinding{{Name: "ws", ContainerID: "c-1"}})
	res, err := d.Dispatch(context.Background(), output.LLMToolCall{
		Name:      "give_up",
		Arguments: json.RawMessage(`{"reason":"stuck"}`),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !res.Abort || res.Stop != ticketexecution.StoppedReasonGaveUp {
		t.Errorf("Result = %+v", res)
	}
}

// TestDispatch_RuntimeError surfaces an Exec failure as a Go error so
// the loop can record StoppedReasonToolError.
func TestDispatch_RuntimeError(t *testing.T) {
	rt := &fakeRuntime{exec: func(_ string, _ []string) (output.ExecResult, error) {
		return output.ExecResult{}, errors.New("container died")
	}}
	d := tools.NewDispatcher(rt, []tools.WorkspaceBinding{{Name: "ws", ContainerID: "c-1"}})
	_, err := d.Dispatch(context.Background(), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`{"workspace":"ws","path":"foo.txt"}`),
	})
	if err == nil {
		t.Fatal("expected runtime error, got nil")
	}
}

// TestDispatch_MissingWorkspace_Feedback returns structured feedback
// when the `workspace` argument is absent — no Go error, no Abort.
func TestDispatch_MissingWorkspace_Feedback(t *testing.T) {
	d := tools.NewDispatcher(nil, []tools.WorkspaceBinding{{Name: "ws", ContainerID: "c-1"}})
	res, err := d.Dispatch(context.Background(), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`{"path":"foo.txt"}`),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res.Content, "missing") || !strings.Contains(res.Content, "workspace") {
		t.Errorf("Content = %q, want missing-workspace feedback", res.Content)
	}
	if res.Abort {
		t.Error("Abort = true, want false")
	}
}

// TestDispatch_UnknownWorkspace_Feedback returns structured feedback that
// lists available workspaces when an unregistered name is used.
func TestDispatch_UnknownWorkspace_Feedback(t *testing.T) {
	d := tools.NewDispatcher(nil, []tools.WorkspaceBinding{{Name: "ws", ContainerID: "c-1"}})
	res, err := d.Dispatch(context.Background(), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`{"workspace":"nope","path":"foo.txt"}`),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res.Content, "nope") || !strings.Contains(res.Content, "ws") {
		t.Errorf("Content = %q, want unknown-workspace feedback naming 'nope' and available 'ws'", res.Content)
	}
	if res.Abort {
		t.Error("Abort = true, want false")
	}
}

// TestDispatch_PathRefused: paths outside /workspace come back as
// structured feedback.
func TestDispatch_PathRefused(t *testing.T) {
	d := tools.NewDispatcher(nil, []tools.WorkspaceBinding{{Name: "ws", ContainerID: "c-1"}})
	res, err := d.Dispatch(context.Background(), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`{"workspace":"ws","path":"/etc/passwd"}`),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(res.Content, "outside") {
		t.Errorf("Content = %q", res.Content)
	}
}

// TestDispatch_Truncates clips an oversized stdout to MaxResultBytes
// and appends the sentinel.
func TestDispatch_Truncates(t *testing.T) {
	big := strings.Repeat("x", tools.MaxResultBytes*2)
	rt := &fakeRuntime{exec: func(_ string, _ []string) (output.ExecResult, error) {
		return output.ExecResult{ExitCode: 0, Stdout: big}, nil
	}}
	d := tools.NewDispatcher(rt, []tools.WorkspaceBinding{{Name: "ws", ContainerID: "c-1"}})
	res, err := d.Dispatch(context.Background(), output.LLMToolCall{
		Name:      "read_file",
		Arguments: json.RawMessage(`{"workspace":"ws","path":"big.txt"}`),
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(res.Content) > tools.MaxResultBytes {
		t.Errorf("Content len = %d, want <= %d", len(res.Content), tools.MaxResultBytes)
	}
	if !strings.HasSuffix(res.Content, tools.TruncationSentinel) {
		t.Errorf("Content does not end with truncation sentinel")
	}
}
