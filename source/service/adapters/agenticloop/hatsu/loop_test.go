package hatsu

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/tickets/execution/process"
	"naokiagents/service/core/application/usecases/tickets/execution/tools"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

// fakeAgent replays scripted SendMessage responses in order. Once
// exhausted, it returns the trailing "stop" response repeatedly.
type fakeAgent struct {
	responses []output.LLMAgentResponse
	errs      []error
	limits    output.ModelLimits
	calls     int
}

func (f *fakeAgent) SendMessage(_ context.Context, _ []output.LLMMessage,
	_ []output.ToolSchema, _ output.LLMAgentOptions,
) (output.LLMAgentResponse, error) {
	idx := f.calls
	f.calls++
	if idx < len(f.errs) && f.errs[idx] != nil {
		return output.LLMAgentResponse{}, f.errs[idx]
	}
	if idx < len(f.responses) {
		return f.responses[idx], nil
	}
	// Repeat the last scripted response so iteration-cap tests can
	// drive an arbitrary number of turns from one entry.
	if len(f.responses) > 0 {
		return f.responses[len(f.responses)-1], nil
	}
	return output.LLMAgentResponse{Content: "fallback", FinishReason: output.FinishStop}, nil
}

func (f *fakeAgent) ModelLimits(string) output.ModelLimits { return f.limits }

// fakeRuntime is just enough of [output.ContainerRuntime] to back a
// dispatcher; tools tests cover dispatch behavior in detail. Here we
// only need Exec to succeed for the rare case the loop dispatches a
// non-virtual call.
type fakeRuntime struct{}

func (fakeRuntime) Exec(_ context.Context, _ string, _ []string, _ string) (output.ExecResult, error) {
	return output.ExecResult{ExitCode: 0, Stdout: "ok"}, nil
}
func (fakeRuntime) Create(context.Context, output.ContainerConfig) (string, error) {
	return "", nil
}
func (fakeRuntime) Start(context.Context, string) error               { return nil }
func (fakeRuntime) Stop(context.Context, string, time.Duration) error { return nil }
func (fakeRuntime) Remove(context.Context, string) error              { return nil }
func (fakeRuntime) CopyTo(context.Context, string, string, string) error {
	return nil
}
func (fakeRuntime) CopyFrom(context.Context, string, string, string) error {
	return nil
}
func (fakeRuntime) Logs(context.Context, string) (io.ReadCloser, io.ReadCloser, error) {
	return nil, nil, nil
}
func (fakeRuntime) List(context.Context, map[string]string) ([]output.ContainerInfo, error) {
	return nil, nil
}

func newInput() process.LoopInput {
	return process.LoopInput{
		Dispatcher: tools.NewDispatcher(fakeRuntime{}, []tools.WorkspaceBinding{{Name: "repo", ContainerID: "c-1"}}),
		Workspaces: []process.WorkspaceDescriptor{{Name: "repo", FullName: "acme/repo", DefaultBranch: "main"}},
		Ticket:     &ticket.Ticket{ID: "t-1", Name: "Add feature", Description: "do it"},
	}
}

// TestRun_DoneVirtualTool stops with StoppedReasonDone and reports the
// summary as FinalMessage.
func TestRun_DoneVirtualTool(t *testing.T) {
	agent := &fakeAgent{responses: []output.LLMAgentResponse{{
		ToolCalls: []output.LLMToolCall{{
			ID: "c1", Name: "done",
			Arguments: json.RawMessage(`{"summary":"all good"}`),
		}},
		FinishReason: output.FinishToolUse,
		Usage:        output.LLMTokenUsage{TotalTokens: 100},
	}}}
	e := New(agent, Config{MaxIterations: 5, MaxLLMRetries: 0,
		LLMRetryBaseDelay: time.Millisecond, LLMRetryMaxDelay: time.Millisecond}, nil)
	res, err := e.Run(context.Background(), newInput())
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.StoppedReason != ticketexecution.StoppedReasonDone {
		t.Errorf("StoppedReason = %q, want Done", res.StoppedReason)
	}
	if res.FinalMessage != "all good" {
		t.Errorf("FinalMessage = %q, want %q", res.FinalMessage, "all good")
	}
	if res.IterationCount != 1 {
		t.Errorf("IterationCount = %d, want 1", res.IterationCount)
	}
	if res.TokensUsed != 100 {
		t.Errorf("TokensUsed = %d, want 100", res.TokensUsed)
	}
}

// TestRun_GiveUpVirtualTool maps to StoppedReasonGaveUp.
func TestRun_GiveUpVirtualTool(t *testing.T) {
	agent := &fakeAgent{responses: []output.LLMAgentResponse{{
		ToolCalls: []output.LLMToolCall{{
			ID: "c1", Name: "give_up",
			Arguments: json.RawMessage(`{"reason":"no idea"}`),
		}},
		FinishReason: output.FinishToolUse,
	}}}
	e := New(agent, Config{MaxIterations: 5, MaxLLMRetries: 0}, nil)
	res, _ := e.Run(context.Background(), newInput())
	if res.StoppedReason != ticketexecution.StoppedReasonGaveUp {
		t.Errorf("StoppedReason = %q, want GaveUp", res.StoppedReason)
	}
	if res.FinalMessage != "no idea" {
		t.Errorf("FinalMessage = %q, want %q", res.FinalMessage, "no idea")
	}
}

// TestRun_NaturalCompletion: assistant emits text only with FinishStop
// → treated as Done.
func TestRun_NaturalCompletion(t *testing.T) {
	agent := &fakeAgent{responses: []output.LLMAgentResponse{{
		Content:      "I'm done.",
		FinishReason: output.FinishStop,
	}}}
	e := New(agent, Config{MaxIterations: 2, MaxLLMRetries: 0}, nil)
	res, _ := e.Run(context.Background(), newInput())
	if res.StoppedReason != ticketexecution.StoppedReasonDone {
		t.Errorf("StoppedReason = %q, want Done", res.StoppedReason)
	}
	if res.FinalMessage != "I'm done." {
		t.Errorf("FinalMessage = %q", res.FinalMessage)
	}
}

// TestRun_IterationCap: agent never calls done → loop stops at the cap
// with StoppedReasonBudgetIterations.
func TestRun_IterationCap(t *testing.T) {
	agent := &fakeAgent{responses: []output.LLMAgentResponse{{
		Content:      "thinking...",
		FinishReason: output.FinishLength, // forces continue
	}}}
	e := New(agent, Config{MaxIterations: 3, MaxLLMRetries: 0}, nil)
	res, _ := e.Run(context.Background(), newInput())
	if res.StoppedReason != ticketexecution.StoppedReasonBudgetIterations {
		t.Errorf("StoppedReason = %q, want BudgetIterations", res.StoppedReason)
	}
	if res.IterationCount != 3 {
		t.Errorf("IterationCount = %d, want 3", res.IterationCount)
	}
}

// TestRun_TokenCap: explicit MaxTokens caps cumulative summed usage.
func TestRun_TokenCap(t *testing.T) {
	agent := &fakeAgent{
		limits: output.ModelLimits{ContextWindow: 100, MaxOutput: 50},
		responses: []output.LLMAgentResponse{{
			Content:      "...",
			FinishReason: output.FinishLength,
			Usage:        output.LLMTokenUsage{TotalTokens: 150},
		}},
	}
	e := New(agent, Config{
		MaxIterations: 10,
		MaxTokens:     100,
		MaxLLMRetries: 0,
	}, nil)
	res, _ := e.Run(context.Background(), newInput())
	if res.StoppedReason != ticketexecution.StoppedReasonBudgetTokens {
		t.Errorf("StoppedReason = %q, want BudgetTokens", res.StoppedReason)
	}
}

// TestRun_PermanentLLMError: ErrLLMPermanent bypasses retry and stops
// the loop with ProviderError.
func TestRun_PermanentLLMError(t *testing.T) {
	agent := &fakeAgent{errs: []error{output.ErrLLMPermanent}}
	e := New(agent, Config{MaxIterations: 5, MaxLLMRetries: 3,
		LLMRetryBaseDelay: time.Millisecond, LLMRetryMaxDelay: time.Millisecond}, nil)
	res, _ := e.Run(context.Background(), newInput())
	if res.StoppedReason != ticketexecution.StoppedReasonProviderError {
		t.Errorf("StoppedReason = %q, want ProviderError", res.StoppedReason)
	}
}

// TestRun_RefusalShortCircuits — refusal is terminal, no retry.
func TestRun_RefusalShortCircuits(t *testing.T) {
	agent := &fakeAgent{errs: []error{output.ErrLLMRefusal}}
	e := New(agent, Config{MaxIterations: 5, MaxLLMRetries: 3,
		LLMRetryBaseDelay: time.Millisecond, LLMRetryMaxDelay: time.Millisecond}, nil)
	res, _ := e.Run(context.Background(), newInput())
	if res.StoppedReason != ticketexecution.StoppedReasonProviderError {
		t.Errorf("StoppedReason = %q, want ProviderError (refusal)", res.StoppedReason)
	}
	if !errors.Is(output.ErrLLMRefusal, output.ErrLLMRefusal) {
		t.Fatal("sentinel sanity check failed")
	}
}

// TestRun_TransientThenSuccess retries through transient errors.
func TestRun_TransientThenSuccess(t *testing.T) {
	agent := &fakeAgent{
		errs: []error{output.ErrLLMTransient, output.ErrLLMTransient, nil},
		responses: []output.LLMAgentResponse{{}, {}, {
			ToolCalls: []output.LLMToolCall{{
				ID: "c1", Name: "done",
				Arguments: json.RawMessage(`{"summary":"recovered"}`),
			}},
			FinishReason: output.FinishToolUse,
		}},
	}
	e := New(agent, Config{
		MaxIterations:     5,
		MaxLLMRetries:     3,
		LLMRetryBaseDelay: time.Millisecond,
		LLMRetryMaxDelay:  time.Millisecond,
	}, nil)
	res, _ := e.Run(context.Background(), newInput())
	if res.StoppedReason != ticketexecution.StoppedReasonDone {
		t.Errorf("StoppedReason = %q, want Done", res.StoppedReason)
	}
	if res.FinalMessage != "recovered" {
		t.Errorf("FinalMessage = %q", res.FinalMessage)
	}
}

// TestStallDetector_SpinningTriggers checks the SHA-based identical-call
// detector fires after the spin threshold.
func TestStallDetector_SpinningTriggers(t *testing.T) {
	sd := newStallDetector(3, 10)
	tc := output.LLMToolCall{ID: "x", Name: "read_file", Arguments: json.RawMessage(`{"path":"foo"}`)}
	for i := 0; i < 2; i++ {
		if got := sd.recordOne(tc); got != stallNone {
			t.Fatalf("iter %d got %v, want stallNone", i, got)
		}
	}
	if got := sd.recordOne(tc); got != stallSpinning {
		t.Errorf("third identical call got %v, want stallSpinning", got)
	}
}

// TestAllReadOnly: a batch with only read-only tools fans out.
func TestAllReadOnly(t *testing.T) {
	if !allReadOnly([]output.LLMToolCall{{Name: "read_file"}, {Name: "list_dir"}}) {
		t.Error("expected true for read-only batch")
	}
	if allReadOnly([]output.LLMToolCall{{Name: "read_file"}, {Name: "write_file"}}) {
		t.Error("expected false when any tool is mutating")
	}
}
