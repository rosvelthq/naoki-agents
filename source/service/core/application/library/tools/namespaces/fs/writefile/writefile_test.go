package writefile_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/service/core/application/library/tools/internal/core"
	"naokiagents/service/core/application/library/tools/namespaces/fs/writefile"
	"naokiagents/service/core/application/unit"
)

func TestRun_RefusesProtectedGitignore(t *testing.T) {
	t.Parallel()
	env := &memEnv{files: map[string]string{"/workspace/.gitignore": "node_modules/\n"}}
	tools := &countTools{}
	ctx := core.WithWorkspaceTools(context.Background(), tools)
	res, err := writefile.Run(ctx, env, json.RawMessage(`{
		"path":".gitignore",
		"content":"node_modules/\n.naoki/\n"
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "WARNING") && !strings.Contains(res.Content, ".naoki") {
		t.Fatalf("content=%q", res.Content)
	}
	if strings.Contains(env.files["/workspace/.gitignore"], ".naoki") {
		t.Fatal("must not write")
	}
	if tools.calls != 0 {
		t.Fatal("protected write reached pod before API gate")
	}
}

func TestRun_AllowsConfirmedProtectedGitignore(t *testing.T) {
	t.Parallel()
	env := &memEnv{files: map[string]string{"/workspace/.gitignore": "node_modules/\n"}}
	payload, _ := json.Marshal(map[string]any{
		"path":              ".gitignore",
		"content":           "node_modules/\n.naoki/\n",
		"confirm_protected": true,
		"reason":            "integration fixture must hide naokifile for this harness only",
	})
	res, err := writefile.Run(context.Background(), env, payload)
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

type memEnv struct {
	files map[string]string
}

type countTools struct{ calls int }

func (t *countTools) RunTool(context.Context, string, json.RawMessage) (unit.ToolResult, error) {
	t.calls++
	return unit.ToolResult{OK: true}, nil
}

func (*memEnv) Key() string       { return "mem" }
func (*memEnv) Ref() string       { return "mem" }
func (*memEnv) Disconnect() error { return nil }

func (e *memEnv) Exec(_ context.Context, command []string, _ string) (unit.Result, error) {
	joined := strings.Join(command, " ")
	switch {
	case len(command) >= 2 && command[0] == "cat":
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
