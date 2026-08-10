package persistagent_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/sessions/persistagent"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

func TestNewService_RequiresDeps(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic without llm")
		}
	}()
	_ = persistagent.NewService(persistagent.Deps{Loop: &stubLoop{}})
}

func TestRun_SkipCleanTree(t *testing.T) {
	t.Parallel()
	env := &fakeEnv{status: ""}
	loop := &stubLoop{}
	svc := persistagent.NewService(persistagent.Deps{
		LLM:  &stubLLM{},
		Loop: loop,
	})
	res, err := svc.Run(context.Background(), interfaces.PersistAgentInput{
		Environment:   env,
		WorkspacePath: "/workspace",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Action != interfaces.PersistActionSkip {
		t.Fatalf("action=%s want skip", res.Action)
	}
	if loop.loopCalls != 0 {
		t.Fatalf("loop should not run on clean tree")
	}
}

func TestRun_CommitViaTool(t *testing.T) {
	t.Parallel()
	env := &fakeEnv{status: " M src/main.go"}
	loop := &stubLoop{
		run: func(ctx context.Context, in agentloopsvc.RunInput) (agentloopsvc.RunResult, error) {
			for _, tool := range in.Tools {
				if tool.Schema().Name != "commit_and_push" {
					continue
				}
				args, _ := json.Marshal(map[string]any{"message": "feat: save work"})
				out, err := tool.Execute(ctx, output.LLMToolCall{Name: "commit_and_push", Arguments: args})
				if err != nil {
					return agentloopsvc.RunResult{}, err
				}
				return agentloopsvc.RunResult{StopReason: out.StopReason, FinalMessage: out.Content}, nil
			}
			return agentloopsvc.RunResult{}, nil
		},
	}
	svc := persistagent.NewService(persistagent.Deps{
		LLM:          &stubLLM{},
		Loop:         loop,
		Timeout:      time.Minute,
		DefaultModel: "deepseek/deepseek-v4-flash",
	})
	res, err := svc.Run(context.Background(), interfaces.PersistAgentInput{
		Environment:   env,
		WorkspacePath: "/workspace",
		Model:         "deepseek/deepseek-v4-pro",
	})
	if err != nil {
		t.Fatal(err)
	}
	if loop.lastModel != "deepseek/deepseek-v4-pro" {
		t.Fatalf("loop model=%q want turn model", loop.lastModel)
	}
	if res.Action != interfaces.PersistActionCommit {
		t.Fatalf("action=%s failure=%s", res.Action, res.Failure)
	}
	if res.CommitSHA != "abc12345deadbeef" {
		t.Fatalf("sha=%q", res.CommitSHA)
	}
	if res.CommitMessage != "feat: save work" {
		t.Fatalf("message=%q", res.CommitMessage)
	}
}

func TestRun_RejectViaTool(t *testing.T) {
	t.Parallel()
	env := &fakeEnv{status: "?? .env"}
	loop := &stubLoop{
		run: func(ctx context.Context, in agentloopsvc.RunInput) (agentloopsvc.RunResult, error) {
			for _, tool := range in.Tools {
				if tool.Schema().Name != "reject" {
					continue
				}
				args, _ := json.Marshal(map[string]any{"reason": "secret .env"})
				out, err := tool.Execute(ctx, output.LLMToolCall{Name: "reject", Arguments: args})
				if err != nil {
					return agentloopsvc.RunResult{}, err
				}
				return agentloopsvc.RunResult{StopReason: out.StopReason, FinalMessage: out.Content}, nil
			}
			return agentloopsvc.RunResult{}, nil
		},
	}
	svc := persistagent.NewService(persistagent.Deps{
		LLM:          &stubLLM{},
		Loop:         loop,
		DefaultModel: "deepseek/deepseek-v4-flash",
	})
	res, err := svc.Run(context.Background(), interfaces.PersistAgentInput{
		Environment:   env,
		WorkspacePath: "/workspace",
	})
	if err != nil {
		t.Fatal(err)
	}
	if loop.lastModel != "deepseek/deepseek-v4-flash" {
		t.Fatalf("loop model=%q want default model", loop.lastModel)
	}
	if res.Action != interfaces.PersistActionReject {
		t.Fatalf("action=%s", res.Action)
	}
	if !strings.Contains(res.RejectReason, "secret") {
		t.Fatalf("reason=%q", res.RejectReason)
	}
}

func TestRun_EnvModelOverridesTurn(t *testing.T) {
	t.Parallel()
	env := &fakeEnv{status: " M src/main.go"}
	loop := &stubLoop{
		run: func(ctx context.Context, in agentloopsvc.RunInput) (agentloopsvc.RunResult, error) {
			return agentloopsvc.RunResult{FinalMessage: "skip"}, nil
		},
	}
	svc := persistagent.NewService(persistagent.Deps{
		LLM:          &stubLLM{},
		Loop:         loop,
		Model:        "deepseek/deepseek-v4-flash",
		DefaultModel: "deepseek/deepseek-v4-pro",
	})
	_, err := svc.Run(context.Background(), interfaces.PersistAgentInput{
		Environment:   env,
		WorkspacePath: "/workspace",
		Model:         "anthropic/claude-sonnet-4-6",
	})
	if err != nil {
		t.Fatal(err)
	}
	if loop.lastModel != "deepseek/deepseek-v4-flash" {
		t.Fatalf("loop model=%q want env override", loop.lastModel)
	}
}

func TestRun_EmptyModelFailsSoft(t *testing.T) {
	t.Parallel()
	env := &fakeEnv{status: " M src/main.go"}
	loop := &stubLoop{}
	svc := persistagent.NewService(persistagent.Deps{
		LLM:  &stubLLM{},
		Loop: loop,
	})
	res, err := svc.Run(context.Background(), interfaces.PersistAgentInput{
		Environment:   env,
		WorkspacePath: "/workspace",
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Action != interfaces.PersistActionFailed {
		t.Fatalf("action=%s want failed", res.Action)
	}
	if !strings.Contains(res.Failure, "model is empty") {
		t.Fatalf("failure=%q", res.Failure)
	}
	if loop.loopCalls != 0 {
		t.Fatalf("loop must not run without model, calls=%d", loop.loopCalls)
	}
}

type stubLLM struct{}

func (stubLLM) Complete(context.Context, []output.LLMMessage, output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	return output.LLMCompleteResult{}, nil
}
func (stubLLM) SendMessage(context.Context, []output.LLMMessage, []output.ToolSchema, output.LLMSendOptions) (output.LLMSendResponse, error) {
	return output.LLMSendResponse{}, nil
}
func (stubLLM) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }

type stubLoop struct {
	run       func(context.Context, agentloopsvc.RunInput) (agentloopsvc.RunResult, error)
	loopCalls int
	lastModel string
}

func (l *stubLoop) Run(ctx context.Context, in agentloopsvc.RunInput) (agentloopsvc.RunResult, error) {
	l.loopCalls++
	l.lastModel = in.Options.Model
	if l.run != nil {
		return l.run(ctx, in)
	}
	return agentloopsvc.RunResult{}, nil
}

type fakeEnv struct {
	status string
}

func (e *fakeEnv) Name() string                     { return "fake" }
func (e *fakeEnv) Config() output.EnvironmentConfig { return output.EnvironmentConfig{} }
func (e *fakeEnv) Status() output.EnvironmentStatus { return output.EnvironmentActive }
func (e *fakeEnv) Disconnect() error                { return nil }

func (e *fakeEnv) Exec(_ context.Context, command []string, _ string) (output.ExecResult, error) {
	joined := strings.Join(command, " ")
	dirty := strings.TrimSpace(e.status) != ""
	switch {
	case len(command) >= 2 && command[0] == "sh" && command[1] == "-c":
		return output.ExecResult{ExitCode: 0, Stdout: fmt.Sprintf(
			"REPO=true\nBRANCH=naoki/ticket-1\nHEAD=abc12345deadbeef\nDIRTY=%t\nAHEAD=false\n", dirty,
		)}, nil
	case strings.Contains(joined, "status --porcelain"):
		return output.ExecResult{ExitCode: 0, Stdout: e.status}, nil
	case strings.Contains(joined, "rev-parse --abbrev-ref"):
		return output.ExecResult{ExitCode: 0, Stdout: "naoki/ticket-1\n"}, nil
	case strings.Contains(joined, "rev-parse HEAD"):
		return output.ExecResult{ExitCode: 0, Stdout: "abc12345deadbeef\n"}, nil
	case strings.Contains(joined, "git") && strings.Contains(joined, "add"):
		return output.ExecResult{ExitCode: 0}, nil
	case strings.Contains(joined, "commit"):
		return output.ExecResult{ExitCode: 0}, nil
	case strings.Contains(joined, "push"):
		return output.ExecResult{ExitCode: 0}, nil
	default:
		return output.ExecResult{ExitCode: 0}, nil
	}
}
