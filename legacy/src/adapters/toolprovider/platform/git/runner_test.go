package git_test

import (
	"context"
	"strings"
)

// mockRunner records commands and returns canned responses.
type mockRunner struct {
	calls   []string
	outputs map[string]string
}

func newMockRunner() *mockRunner {
	return &mockRunner{outputs: make(map[string]string)}
}

func (m *mockRunner) Run(_ context.Context, dir string, name string, args ...string) (string, error) {
	cmd := name + " " + strings.Join(args, " ")
	m.calls = append(m.calls, cmd)

	for prefix, out := range m.outputs {
		if strings.HasPrefix(cmd, prefix) {
			return out, nil
		}
	}
	return "", nil
}
