package shell_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/adapters/toolprovider/platform/shell"
)

type mockRunner struct {
	lastCmd string
}

func (m *mockRunner) Run(_ context.Context, _ string, name string, args ...string) (string, error) {
	m.lastCmd = name + " " + strings.Join(args, " ")
	return "mock output", nil
}

func TestExecHandler(t *testing.T) {
	r := &mockRunner{}
	handler := shell.NewExecHandler("/workspace", r)

	args, _ := json.Marshal(map[string]any{"command": "echo hello"})
	out, err := handler(context.Background(), args)
	if err != nil {
		t.Fatal(err)
	}
	if out != "mock output" {
		t.Errorf("got %q", out)
	}
	if !strings.Contains(r.lastCmd, "echo hello") {
		t.Errorf("expected echo hello in command: %s", r.lastCmd)
	}
}
