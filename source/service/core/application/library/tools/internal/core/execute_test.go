package core_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/application/unit"
	"naokiagents/service/core/ports/output"
)

type stubHost struct {
	names []string
}

func (h stubHost) WorkspaceNames() []string { return h.names }
func (stubHost) ResolveWorkspace(string) (unit.Executor, bool) {
	return nil, false
}
func (stubHost) WorkspaceTools(string) unit.Tools { return nil }

func TestExecuteWorkspace_MissingHintDoesNotForceEnableOnPlanning(t *testing.T) {
	t.Parallel()
	out, err := core.ExecuteWorkspace(context.Background(), stubHost{}, "list_dir", output.LLMToolCall{
		Arguments: json.RawMessage(`{}`),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		OK   bool   `json:"ok"`
		Hint string `json:"hint"`
	}
	if err := json.Unmarshal([]byte(out.Content), &payload); err != nil {
		t.Fatalf("content: %v (%s)", err, out.Content)
	}
	if payload.OK {
		t.Fatal("expected ok=false")
	}
	if !strings.Contains(payload.Hint, "available") {
		t.Fatalf("hint must point at available list, got %q", payload.Hint)
	}
	if strings.Contains(payload.Hint, "naoki_enable_workspace") {
		t.Fatalf("hint must not steer toward enable_workspace, got %q", payload.Hint)
	}
}

func TestExecuteWorkspace_UnknownWorkspaceSameHint(t *testing.T) {
	t.Parallel()
	out, err := core.ExecuteWorkspace(context.Background(), stubHost{}, "read_file", output.LLMToolCall{
		Arguments: json.RawMessage(`{"workspace":"ghost"}`),
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.Content, "naoki_enable_workspace") {
		t.Fatalf("content must not steer toward enable_workspace: %s", out.Content)
	}
	if !strings.Contains(out.Content, "unknown workspace") || !strings.Contains(out.Content, "ghost") {
		t.Fatalf("content = %s", out.Content)
	}
}

func TestDecodeArgsRejectsUnknownWithSuggestion(t *testing.T) {
	var args struct {
		Path    string `json:"path"`
		Pattern string `json:"pattern"`
	}
	err := core.DecodeArgs(json.RawMessage(`{"workspace":"ws","search_root":"src"}`), &args)
	if err == nil || !strings.Contains(err.Error(), `unknown argument "search_root"; did you mean "path"?`) || !strings.Contains(err.Error(), "valid:") {
		t.Fatalf("err=%v", err)
	}
}
