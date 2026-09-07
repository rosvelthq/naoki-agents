package persistagent_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/sessions/persistagent"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/core/ports/output/pod"
)

func TestEditGitignore_WarnsThenAllowsProtected(t *testing.T) {
	t.Parallel()
	env := &gitignoreEnv{files: map[string]string{"/workspace/.gitignore": "node_modules/\n"}, status: " M src/main.go"}
	var sawWarn, sawConfirm bool
	loop := &stubLoop{
		run: func(ctx context.Context, in agentloopsvc.RunInput) (agentloopsvc.RunResult, error) {
			var edit agentloopsvc.Tool
			for _, tool := range in.Tools {
				if tool.Schema().Name == "edit_gitignore" {
					edit = tool
					break
				}
			}
			if edit == nil {
				t.Fatal("edit_gitignore missing")
			}
			args, _ := json.Marshal(map[string]any{"patterns": []string{".naoki/"}})
			out, err := edit.Execute(ctx, output.LLMToolCall{Name: "edit_gitignore", Arguments: args})
			if err != nil {
				return agentloopsvc.RunResult{}, err
			}
			if !strings.Contains(out.Content, "WARNING") || !strings.Contains(out.Content, ".naoki") {
				t.Fatalf("expected warning, got %q", out.Content)
			}
			sawWarn = true
			if strings.Contains(env.files["/workspace/.gitignore"], ".naoki") {
				t.Fatal("warning path must not write .naoki")
			}

			args2, _ := json.Marshal(map[string]any{
				"patterns":          []string{".naoki/"},
				"confirm_protected": true,
				"reason":            "integration fixture must hide naokifile for this test harness only",
			})
			out2, err := edit.Execute(ctx, output.LLMToolCall{Name: "edit_gitignore", Arguments: args2})
			if err != nil {
				return agentloopsvc.RunResult{}, err
			}
			if !strings.Contains(out2.Content, "added") {
				t.Fatalf("expected add after confirm, got %q", out2.Content)
			}
			sawConfirm = true
			if !strings.Contains(env.files["/workspace/.gitignore"], ".naoki/") {
				t.Fatal("confirm path should write .naoki/")
			}
			return agentloopsvc.RunResult{FinalMessage: "ok"}, nil
		},
	}
	svc := persistagent.NewService(persistagent.Deps{
		LLM:          &stubLLM{},
		Loop:         loop,
		DefaultModel: "deepseek/deepseek-v4-flash",
	})
	_, err := svc.Run(context.Background(), interfaces.PersistAgentInput{
		Pod:   env,
		WorkspacePath: "/workspace",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !sawWarn || !sawConfirm {
		t.Fatalf("warn=%v confirm=%v", sawWarn, sawConfirm)
	}
}

func TestEditGitignore_SafePatternsStillWork(t *testing.T) {
	t.Parallel()
	env := &gitignoreEnv{files: map[string]string{"/workspace/.gitignore": ""}, status: " M a.go"}
	loop := &stubLoop{
		run: func(ctx context.Context, in agentloopsvc.RunInput) (agentloopsvc.RunResult, error) {
			for _, tool := range in.Tools {
				if tool.Schema().Name != "edit_gitignore" {
					continue
				}
				args, _ := json.Marshal(map[string]any{"patterns": []string{"node_modules/", ".next/"}})
				out, err := tool.Execute(ctx, output.LLMToolCall{Name: "edit_gitignore", Arguments: args})
				if err != nil {
					return agentloopsvc.RunResult{}, err
				}
				if !strings.Contains(out.Content, "node_modules/") {
					t.Fatalf("got %q", out.Content)
				}
				return agentloopsvc.RunResult{FinalMessage: "ok"}, nil
			}
			return agentloopsvc.RunResult{}, nil
		},
	}
	svc := persistagent.NewService(persistagent.Deps{
		LLM:          &stubLLM{},
		Loop:         loop,
		DefaultModel: "deepseek/deepseek-v4-flash",
	})
	_, err := svc.Run(context.Background(), interfaces.PersistAgentInput{
		Pod:   env,
		WorkspacePath: "/workspace",
	})
	if err != nil {
		t.Fatal(err)
	}
}

type gitignoreEnv struct {
	files  map[string]string
	status string
}

func (e *gitignoreEnv) Key() string                     { return "gitignore-env" }
func (e *gitignoreEnv) Ref() string { return "gitignore-env" }
func (e *gitignoreEnv) Spec() pod.Spec { return pod.Spec{} }
func (e *gitignoreEnv) Status() pod.Status { return pod.StatusActive }
func (e *gitignoreEnv) Disconnect() error                { return nil }

func (e *gitignoreEnv) Exec(_ context.Context, command []string, _ string) (pod.ExecResult, error) {
	joined := strings.Join(command, " ")
	switch {
	case len(command) >= 2 && command[0] == "sh" && command[1] == "-c":
		script := ""
		if len(command) > 2 {
			script = command[2]
		}
		if strings.Contains(script, "base64 -d >") {
			parts := strings.Split(script, "'")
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
			return pod.ExecResult{ExitCode: 0}, nil
		}
		dirty := strings.TrimSpace(e.status) != ""
		return pod.ExecResult{ExitCode: 0, Stdout: formatGitignoreInspect(dirty)}, nil
	case strings.Contains(joined, "status --porcelain"):
		return pod.ExecResult{ExitCode: 0, Stdout: e.status}, nil
	case len(command) >= 2 && command[0] == "cat":
		p := command[1]
		if e.files != nil {
			if body, ok := e.files[p]; ok {
				return pod.ExecResult{ExitCode: 0, Stdout: body}, nil
			}
		}
		return pod.ExecResult{ExitCode: 1, Stderr: "missing"}, nil
	default:
		return pod.ExecResult{ExitCode: 0}, nil
	}
}

func formatGitignoreInspect(dirty bool) string {
	d := "false"
	if dirty {
		d = "true"
	}
	return "REPO=true\nBRANCH=naoki/ticket-1\nHEAD=abc12345deadbeef\nDIRTY=" + d + "\nAHEAD=false\n"
}
