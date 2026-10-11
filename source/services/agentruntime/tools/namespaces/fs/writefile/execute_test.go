package writefile_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/platform/llm"
	"naokiagents/services/agentruntime/tools/core"
	"naokiagents/services/agentruntime/tools/namespaces/fs/writefile"
	"naokiagents/services/agentruntime/tools/unit"
)

func TestRun_RefusesProtectedGitignore(t *testing.T) {
	t.Parallel()
	env := &memEnv{files: map[string]string{"/workspace/.gitignore": "node_modules/\n"}}
	res, err := writefile.New(testHost{env}, naokiGuard{}).Execute(context.Background(), llm.ToolCall{Arguments: json.RawMessage(`{
		"workspace":"ws",
		"path":".gitignore",
		"content":"node_modules/\n.naoki/\n"
	}`)})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "WARNING") && !strings.Contains(res.Content, ".naoki") {
		t.Fatalf("content=%q", res.Content)
	}
	if strings.Contains(env.files["/workspace/.gitignore"], ".naoki") {
		t.Fatal("must not write")
	}
}

func TestRun_AllowsConfirmedProtectedGitignore(t *testing.T) {
	t.Parallel()
	env := &memEnv{files: map[string]string{"/workspace/.gitignore": "node_modules/\n"}}
	payload, _ := json.Marshal(map[string]any{
		"workspace":         "ws",
		"path":              ".gitignore",
		"content":           "node_modules/\n.naoki/\n",
		"confirm_protected": true,
		"reason":            "integration fixture must hide naokifile for this harness only",
	})
	res, err := writefile.New(testHost{env}, naokiGuard{}).Execute(context.Background(), llm.ToolCall{Arguments: payload})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "bytes_written") {
		t.Fatalf("content=%q", res.Content)
	}
	if !strings.Contains(env.files["/workspace/.gitignore"], ".naoki/") {
		t.Fatal("expected write after confirm")
	}
}

// A write to a path the guard does not protect goes straight to the file:
// reading it first is the guard's cost, paid only where it applies.
func TestRun_UnprotectedWriteDoesNotReadFirst(t *testing.T) {
	t.Parallel()
	env := &memEnv{files: map[string]string{"/workspace/main.go": "old"}}
	res, err := writefile.New(testHost{env}, naokiGuard{}).Execute(context.Background(), llm.ToolCall{Arguments: json.RawMessage(`{
		"workspace":"ws",
		"path":"main.go",
		"content":"new"
	}`)})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "bytes_written") || env.files["/workspace/main.go"] != "new" {
		t.Fatalf("content=%q files=%v", res.Content, env.files)
	}
	if env.reads != 0 {
		t.Fatalf("reads = %d, want 0 for an unprotected path", env.reads)
	}
}

type memEnv struct {
	files map[string]string
	reads int
}

type testHost struct{ unit.Executor }

func (testHost) WorkspaceNames() []string                        { return []string{"ws"} }
func (h testHost) ResolveWorkspace(string) (unit.Executor, bool) { return h.Executor, true }
func (testHost) WorkspaceTools(string) unit.Tools                { return nil }

type naokiGuard struct{}

func (naokiGuard) Protects(path string) bool { return strings.HasSuffix(path, "/.gitignore") }

func (naokiGuard) Check(_ string, before, after string, confirmed bool, _ string) (string, bool) {
	if confirmed {
		return "", true
	}
	if !strings.Contains(before, ".naoki/") && strings.Contains(after, ".naoki/") {
		return "WARNING: protected .naoki entry", false
	}
	return "", true
}

var _ core.Host = testHost{}

func (*memEnv) Key() string       { return "mem" }
func (*memEnv) Ref() string       { return "mem" }
func (*memEnv) Disconnect() error { return nil }

func (e *memEnv) Exec(_ context.Context, command []string, _ string) (unit.Result, error) {
	joined := strings.Join(command, " ")
	switch {
	case len(command) >= 2 && command[0] == "cat":
		e.reads++
		p := command[1]
		if body, ok := e.files[p]; ok {
			return unit.Result{ExitCode: 0, Stdout: body}, nil
		}
		return unit.Result{ExitCode: 1, Stderr: "missing"}, nil
	case len(command) >= 2 && command[0] == "sh" && command[1] == "-c" && strings.Contains(joined, "base64 -d"):
		parts := strings.Split(command[2], "'")
		if len(parts) >= 6 {
			enc := parts[3]
			p := parts[5]
			raw, err := base64.StdEncoding.DecodeString(enc)
			if err == nil {
				if e.files == nil {
					e.files = map[string]string{}
				}
				e.files[p] = string(raw)
			}
		}
		return unit.Result{ExitCode: 0}, nil
	default:
		return unit.Result{ExitCode: 0}, nil
	}
}
