package hatsu

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	virtualdone "naokiagents/service/core/application/library/tools/namespaces/virtual/done"
	virtualgiveup "naokiagents/service/core/application/library/tools/namespaces/virtual/giveup"
	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/domain/ticketexecution"
	"naokiagents/service/core/ports/output"
)

type fakeAgent struct {
	responses    []output.LLMSendResponse
	errs         []error
	calls        int
	lastOpts     output.LLMSendOptions
	limits       output.ModelLimits
	requests     [][]output.LLMMessage
	toolRequests [][]output.ToolSchema
}

func (f *fakeAgent) SendMessage(_ context.Context, messages []output.LLMMessage,
	tools []output.ToolSchema, opts output.LLMSendOptions,
) (output.LLMSendResponse, error) {
	f.requests = append(f.requests, append([]output.LLMMessage(nil), messages...))
	f.toolRequests = append(f.toolRequests, append([]output.ToolSchema(nil), tools...))
	f.lastOpts = opts
	idx := f.calls
	f.calls++
	if idx < len(f.errs) && f.errs[idx] != nil {
		return output.LLMSendResponse{}, f.errs[idx]
	}
	if idx < len(f.responses) {
		return f.responses[idx], nil
	}
	if len(f.responses) > 0 {
		return f.responses[len(f.responses)-1], nil
	}
	return output.LLMSendResponse{Content: "fallback", FinishReason: output.FinishStop}, nil
}

func (f *fakeAgent) ModelLimits(string) output.ModelLimits { return f.limits }

func (f *fakeAgent) Complete(context.Context, []output.LLMMessage, output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	return output.LLMCompleteResult{}, nil
}

type fakeTool struct {
	name    string
	exec    func(ctx context.Context, call output.LLMToolCall) (agentloop.ToolOutput, error)
	calls   int32
	running int32
	max     int32
}

func (f *fakeTool) Schema() output.ToolSchema {
	return output.ToolSchema{Name: f.name}
}

func (f *fakeTool) ToHumanString(_ output.LLMToolCall) string {
	return f.name
}

func (f *fakeTool) Execute(ctx context.Context, call output.LLMToolCall) (agentloop.ToolOutput, error) {
	atomic.AddInt32(&f.calls, 1)
	running := atomic.AddInt32(&f.running, 1)
	for {
		max := atomic.LoadInt32(&f.max)
		if running <= max || atomic.CompareAndSwapInt32(&f.max, max, running) {
			break
		}
	}
	defer atomic.AddInt32(&f.running, -1)
	if f.exec != nil {
		return f.exec(ctx, call)
	}
	return agentloop.ToolOutput{Content: "ok"}, nil
}

func (f *fakeTool) CallCount() int { return int(atomic.LoadInt32(&f.calls)) }
func (f *fakeTool) MaxConcurrent() int {
	return int(atomic.LoadInt32(&f.max))
}

func newRunInput(agent output.LLMClient, tools ...agentloop.Tool) agentloop.RunInput {
	return agentloop.RunInput{
		Conversation: agentloop.Conversation{{Role: output.LLMRoleSystem, Content: "test agent"}},
		Tools:        tools,
		LLMClient:    agent,
	}
}

func TestRun_ConsecutiveIterationsPreserveRequestPrefix(t *testing.T) {
	agent := &fakeAgent{responses: []output.LLMSendResponse{
		{ToolCalls: []output.LLMToolCall{{ID: "read_file:0", Name: "read_file", Arguments: json.RawMessage(`{}`)}}, FinishReason: output.FinishToolUse},
		{Content: "done", FinishReason: output.FinishStop},
	}}
	in := newRunInput(agent, &fakeTool{name: "write_file"}, &fakeTool{name: "read_file"}, &fakeTool{name: "list_dir"})
	in.Conversation = append(in.Conversation,
		output.LLMMessage{Role: output.LLMRoleUser, Content: "earlier turn"},
		output.LLMMessage{Role: output.LLMRoleAssistant, Content: "earlier answer"},
		output.LLMMessage{Role: output.LLMRoleUser, Content: "read the file"},
	)
	res, err := New(Config{MaxIterations: 2}, nil).Run(context.Background(), in)
	if err != nil || res.StopReason != agentloop.StopDone || len(agent.requests) != 2 {
		t.Fatalf("result=%+v err=%v requests=%d", res, err, len(agent.requests))
	}
	for i, want := range []string{"list_dir", "read_file", "write_file"} {
		if agent.toolRequests[0][i].Name != want {
			t.Fatalf("tool[%d]=%q, want %q", i, agent.toolRequests[0][i].Name, want)
		}
	}
	for i, messages := range agent.requests {
		if len(messages) != len(in.Conversation)+i*2 {
			t.Fatalf("iteration %d messages=%d", i, len(messages))
		}
	}
	prefix := func(i int) []byte {
		t.Helper()
		b, err := json.Marshal(struct {
			Tools    []output.ToolSchema
			Messages []output.LLMMessage
		}{agent.toolRequests[i], agent.requests[i][:len(in.Conversation)]})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if !bytes.Equal(prefix(0), prefix(1)) {
		t.Fatal("system instruction, tools or earlier contents changed between iterations")
	}
}

func TestRun_DoneVirtualTool(t *testing.T) {
	agent := &fakeAgent{responses: []output.LLMSendResponse{{
		ToolCalls: []output.LLMToolCall{{
			ID: "c1", Name: "done",
			Arguments: json.RawMessage(`{"summary":"all good"}`),
		}},
		FinishReason: output.FinishToolUse,
		Usage:        output.LLMTokenUsage{TotalTokens: 100},
	}}}
	e := New(Config{MaxIterations: 5}, nil)
	res, err := e.Run(context.Background(), newRunInput(agent, virtualdone.New(), virtualgiveup.New()))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.StopReason != agentloop.StopDone {
		t.Errorf("StopReason = %q, want DONE", res.StopReason)
	}
	if res.FinalMessage != "all good" {
		t.Errorf("FinalMessage = %q", res.FinalMessage)
	}
	if ticketexecution.StoppedReason(res.StopReason) != ticketexecution.StoppedReasonDone {
		t.Errorf("domain map failed")
	}
}

func TestRun_GiveUpVirtualTool(t *testing.T) {
	agent := &fakeAgent{responses: []output.LLMSendResponse{{
		ToolCalls: []output.LLMToolCall{{
			ID: "c1", Name: "give_up",
			Arguments: json.RawMessage(`{"reason":"cannot proceed"}`),
		}},
		FinishReason: output.FinishToolUse,
	}}}
	e := New(Config{}, nil)
	res, err := e.Run(context.Background(), newRunInput(agent, virtualdone.New(), virtualgiveup.New()))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.StopReason != agentloop.StopGaveUp {
		t.Fatalf("StopReason = %q, want GAVE_UP", res.StopReason)
	}
	if res.FinalMessage != "cannot proceed" {
		t.Fatalf("FinalMessage = %q, want reason", res.FinalMessage)
	}
}

func TestRun_NaturalCompletion(t *testing.T) {
	agent := &fakeAgent{responses: []output.LLMSendResponse{{
		Content:      "finished naturally",
		FinishReason: output.FinishStop,
	}}}
	e := New(Config{}, nil)
	res, err := e.Run(context.Background(), newRunInput(agent))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.StopReason != agentloop.StopDone {
		t.Fatalf("StopReason = %q, want DONE", res.StopReason)
	}
	if res.FinalMessage != "finished naturally" {
		t.Fatalf("FinalMessage = %q", res.FinalMessage)
	}
}

func TestRun_IterationCap(t *testing.T) {
	agent := &fakeAgent{responses: []output.LLMSendResponse{{
		Content:      "keep going",
		FinishReason: output.FinishLength,
	}}}
	e := New(Config{}, nil)
	in := newRunInput(agent)
	in.Options.MaxIterations = 1
	res, err := e.Run(context.Background(), in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.StopReason != agentloop.StopBudgetIterations {
		t.Fatalf("StopReason = %q, want BUDGET_ITERATIONS", res.StopReason)
	}
}

func TestRun_TokenBudgetDoesNotHardStop(t *testing.T) {
	agent := &fakeAgent{responses: []output.LLMSendResponse{{
		Content:      "keep going",
		FinishReason: output.FinishLength,
		Usage:        output.LLMTokenUsage{TotalTokens: 100},
	}}}
	e := New(Config{}, nil)
	in := newRunInput(agent)
	in.Options.MaxTokens = 100   // immediately exceeded
	in.Options.MaxIterations = 5 // the real hard bound
	res, err := e.Run(context.Background(), in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.StopReason == agentloop.StopBudgetTokens {
		t.Fatalf("token budget must not hard-stop; got %q", res.StopReason)
	}
	if res.StopReason != agentloop.StopBudgetIterations {
		t.Fatalf("StopReason = %q, want BUDGET_ITERATIONS", res.StopReason)
	}
}

func TestRun_ReusablePrefixRespectsConfig(t *testing.T) {
	agent := &fakeAgent{responses: []output.LLMSendResponse{{
		Content:      "done",
		FinishReason: output.FinishStop,
	}}}
	e := New(Config{ReusablePrefix: true}, nil)
	if _, err := e.Run(context.Background(), newRunInput(agent)); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !agent.lastOpts.ReusablePrefix {
		t.Fatal("expected ReusablePrefix true when configured")
	}

	agent = &fakeAgent{responses: []output.LLMSendResponse{{
		Content:      "done",
		FinishReason: output.FinishStop,
	}}}
	e = New(Config{}, nil)
	if _, err := e.Run(context.Background(), newRunInput(agent)); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if agent.lastOpts.ReusablePrefix {
		t.Fatal("expected ReusablePrefix false by default")
	}
}

func TestRun_PermanentLLMErrorStopsProvider(t *testing.T) {
	agent := &fakeAgent{errs: []error{output.ErrLLMPermanent}}
	e := New(Config{}, nil)
	res, err := e.Run(context.Background(), newRunInput(agent))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.StopReason != agentloop.StopProviderError {
		t.Fatalf("StopReason = %q, want PROVIDER_ERROR", res.StopReason)
	}
	if !errors.Is(res.ProviderErr, output.ErrLLMPermanent) {
		t.Fatalf("ProviderErr = %v, want the provider error the turn can report", res.ProviderErr)
	}
}

func TestRun_RefusalStopsProvider(t *testing.T) {
	agent := &fakeAgent{errs: []error{output.ErrLLMRefusal}}
	e := New(Config{}, nil)
	res, err := e.Run(context.Background(), newRunInput(agent))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.StopReason != agentloop.StopProviderError {
		t.Fatalf("StopReason = %q, want PROVIDER_ERROR", res.StopReason)
	}
}

func TestRun_TransientAdapterExhaustionDoesNotRetryAtLoopLevel(t *testing.T) {
	agent := &fakeAgent{
		errs: []error{fmt.Errorf("adapter retries exhausted: %w", output.ErrLLMTransient)},
		responses: []output.LLMSendResponse{{
			ToolCalls: []output.LLMToolCall{{
				ID: "c1", Name: "done", Arguments: json.RawMessage(`{"summary":"eventual success"}`),
			}},
			FinishReason: output.FinishToolUse,
		}},
	}
	e := New(Config{}, nil)
	res, err := e.Run(context.Background(), newRunInput(agent, virtualdone.New()))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.StopReason != agentloop.StopProviderError {
		t.Fatalf("StopReason = %q, want PROVIDER_ERROR", res.StopReason)
	}
	if agent.calls != 1 {
		t.Fatalf("SendMessage calls = %d, want 1", agent.calls)
	}
}

func TestRun_ContextOverflowElidesAndRetries(t *testing.T) {
	agent := &fakeAgent{
		errs:      []error{output.ErrLLMContextTooLong, nil},
		responses: []output.LLMSendResponse{{Content: "done", FinishReason: output.FinishStop}},
	}
	in := newRunInput(agent)
	in.Conversation = append(in.Conversation,
		bigToolResult("old", 5_000), bigToolResult("recent-1", 5_000), bigToolResult("recent-2", 5_000))
	res, err := New(Config{MaxIterations: 1, CompactionThresholdTokens: 1_000_000}, nil).Run(context.Background(), in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.StopReason != agentloop.StopDone || agent.calls != 2 {
		t.Fatalf("stop/calls = %q/%d, want DONE/2", res.StopReason, agent.calls)
	}
	if !strings.HasPrefix(agent.requests[1][1].Content, elidedNotice) {
		t.Fatalf("old tool result was not elided before retry: %q", agent.requests[1][1].Content)
	}
}

func TestRun_ContextOverflowExhaustedStopsWithProviderError(t *testing.T) {
	agent := &fakeAgent{errs: []error{output.ErrLLMContextTooLong, output.ErrLLMContextTooLong, output.ErrLLMContextTooLong}}
	in := newRunInput(agent)
	for i := 0; i < 4; i++ {
		in.Conversation = append(in.Conversation, bigToolResult(fmt.Sprintf("tool-%d", i), 5_000))
	}
	res, err := New(Config{MaxIterations: 1, CompactionThresholdTokens: 1_000_000}, nil).Run(context.Background(), in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.StopReason != agentloop.StopProviderError || !errors.Is(res.ProviderErr, output.ErrLLMContextTooLong) {
		t.Fatalf("stop/error = %q/%v, want PROVIDER_ERROR/context too long", res.StopReason, res.ProviderErr)
	}
	if !strings.Contains(res.FinalMessage, "too long for this model's context window") {
		t.Fatalf("FinalMessage = %q, want clear context-limit error", res.FinalMessage)
	}
	if agent.calls != 3 {
		t.Fatalf("SendMessage calls = %d, want 3", agent.calls)
	}
}

func TestRun_ContextOverflowDoesNotRetryWithoutFreedBytes(t *testing.T) {
	agent := &fakeAgent{errs: []error{output.ErrLLMContextTooLong}}
	res, err := New(Config{MaxIterations: 1, CompactionThresholdTokens: 1_000_000}, nil).Run(context.Background(), newRunInput(agent))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.StopReason != agentloop.StopProviderError || agent.calls != 1 {
		t.Fatalf("stop/calls = %q/%d, want PROVIDER_ERROR/1", res.StopReason, agent.calls)
	}
}

func TestRun_WrappedDeadlineDuringLLMIsBudgetWallClock(t *testing.T) {
	// Mimic adapters that rewrite a cancelled stream as a transient provider
	// error after the loop wall clock has already fired.
	agent := &blockingDeadlineAgent{}
	e := New(Config{MaxWallClock: 30 * time.Millisecond}, nil)
	res, err := e.Run(context.Background(), newRunInput(agent))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.StopReason != agentloop.StopBudgetWallClock {
		t.Fatalf("StopReason = %q, want BUDGET_WALL_CLOCK", res.StopReason)
	}
}

type blockingDeadlineAgent struct{}

func (blockingDeadlineAgent) SendMessage(ctx context.Context, _ []output.LLMMessage,
	_ []output.ToolSchema, _ output.LLMSendOptions,
) (output.LLMSendResponse, error) {
	<-ctx.Done()
	// Historic footgun shape: deadline text + ErrLLMTransient, without
	// preserving context.DeadlineExceeded in the unwrap chain.
	return output.LLMSendResponse{}, fmt.Errorf("deepseek: stream: context deadline exceeded: %w", output.ErrLLMTransient)
}

func (blockingDeadlineAgent) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }

func (blockingDeadlineAgent) Complete(context.Context, []output.LLMMessage, output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	return output.LLMCompleteResult{}, nil
}

func TestRun_StallSpinningStopsLoop(t *testing.T) {
	reader := &fakeTool{name: "read_file"}
	agent := &fakeAgent{responses: []output.LLMSendResponse{
		{
			ToolCalls:    []output.LLMToolCall{{ID: "c1", Name: "read_file", Arguments: json.RawMessage(`{"path":"a.txt"}`)}},
			FinishReason: output.FinishToolUse,
		},
		{
			ToolCalls:    []output.LLMToolCall{{ID: "c2", Name: "read_file", Arguments: json.RawMessage(`{"path":"a.txt"}`)}},
			FinishReason: output.FinishToolUse,
		},
		{
			ToolCalls:    []output.LLMToolCall{{ID: "c3", Name: "read_file", Arguments: json.RawMessage(`{"path":"a.txt"}`)}},
			FinishReason: output.FinishToolUse,
		},
		{
			ToolCalls:    []output.LLMToolCall{{ID: "c4", Name: "read_file", Arguments: json.RawMessage(`{"path":"a.txt"}`)}},
			FinishReason: output.FinishToolUse,
		},
		{
			ToolCalls:    []output.LLMToolCall{{ID: "c5", Name: "read_file", Arguments: json.RawMessage(`{"path":"a.txt"}`)}},
			FinishReason: output.FinishToolUse,
		},
	}}
	e := New(Config{StallThreshold: 2, NoProgressThreshold: 20}, nil)
	res, err := e.Run(context.Background(), newRunInput(agent, reader))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.StopReason != agentloop.StopStalled {
		t.Fatalf("StopReason = %q, want STALLED", res.StopReason)
	}
}

func TestRun_AllReadOnlyBatchExecutesConcurrently(t *testing.T) {
	delay := 80 * time.Millisecond
	var active int32
	var peak int32
	enter := func() {
		current := atomic.AddInt32(&active, 1)
		for {
			max := atomic.LoadInt32(&peak)
			if current <= max || atomic.CompareAndSwapInt32(&peak, max, current) {
				return
			}
		}
	}
	leave := func() {
		atomic.AddInt32(&active, -1)
	}
	readFile := &fakeTool{
		name: "read_file",
		exec: func(ctx context.Context, call output.LLMToolCall) (agentloop.ToolOutput, error) {
			enter()
			defer leave()
			time.Sleep(delay)
			return agentloop.ToolOutput{Content: "rf"}, nil
		},
	}
	grep := &fakeTool{
		name: "grep",
		exec: func(ctx context.Context, call output.LLMToolCall) (agentloop.ToolOutput, error) {
			enter()
			defer leave()
			time.Sleep(delay)
			return agentloop.ToolOutput{Content: "g"}, nil
		},
	}
	agent := &fakeAgent{
		responses: []output.LLMSendResponse{
			{
				ToolCalls: []output.LLMToolCall{
					{ID: "c1", Name: "read_file", Arguments: json.RawMessage(`{"path":"a.txt"}`)},
					{ID: "c2", Name: "grep", Arguments: json.RawMessage(`{"path":"a.txt","pattern":"x"}`)},
				},
				FinishReason: output.FinishToolUse,
			},
			{
				ToolCalls: []output.LLMToolCall{
					{ID: "c3", Name: "done", Arguments: json.RawMessage(`{"summary":"done"}`)},
				},
				FinishReason: output.FinishToolUse,
			},
		},
	}
	e := New(Config{}, nil)
	start := time.Now()
	res, err := e.Run(context.Background(), newRunInput(agent, readFile, grep, virtualdone.New()))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.StopReason != agentloop.StopDone {
		t.Fatalf("StopReason = %q, want DONE", res.StopReason)
	}
	if atomic.LoadInt32(&peak) < 2 {
		t.Fatalf("expected concurrent execution, peak=%d", atomic.LoadInt32(&peak))
	}
	if elapsed := time.Since(start); elapsed >= 2*delay {
		t.Fatalf("expected concurrent timing, got elapsed=%v", elapsed)
	}
}

func TestRun_EmitsRunEvents(t *testing.T) {
	var turns, toolCalls, toolResults int
	var finished bool
	events := &agentloop.RunEvents{
		OnTurn: func(_ context.Context, ev agentloop.TurnEvent) {
			turns++
			if ev.Iteration < 1 {
				t.Errorf("turn iteration = %d, want >= 1", ev.Iteration)
			}
			if ev.Err != nil {
				t.Errorf("unexpected turn error: %v", ev.Err)
			}
			if ev.Response == nil {
				t.Error("expected response on success turn")
			}
		},
		OnToolCall: func(_ context.Context, ev agentloop.ToolCallEvent) {
			toolCalls++
			if ev.Call.Name != "done" {
				t.Errorf("tool = %q", ev.Call.Name)
			}
		},
		OnToolResult: func(_ context.Context, ev agentloop.ToolResultEvent) {
			toolResults++
			if ev.Err != nil {
				t.Errorf("unexpected tool err: %v", ev.Err)
			}
		},
		OnFinished: func(_ context.Context, res agentloop.RunResult) {
			finished = true
			if res.StopReason != agentloop.StopDone {
				t.Errorf("finished reason = %q", res.StopReason)
			}
		},
	}
	agent := &fakeAgent{responses: []output.LLMSendResponse{{
		ToolCalls: []output.LLMToolCall{{
			ID: "c1", Name: "done",
			Arguments: json.RawMessage(`{"summary":"ok"}`),
		}},
		FinishReason: output.FinishToolUse,
	}}}
	in := newRunInput(agent, virtualdone.New(), virtualgiveup.New())
	in.Events = events
	e := New(Config{MaxIterations: 5}, nil)
	if _, err := e.Run(context.Background(), in); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if turns != 1 || toolCalls != 1 || toolResults != 1 {
		t.Fatalf("turns=%d toolCalls=%d toolResults=%d", turns, toolCalls, toolResults)
	}
	if !finished {
		t.Fatal("OnFinished not called")
	}
}

func TestRun_OnTurnLLMError(t *testing.T) {
	var turnErr error
	events := &agentloop.RunEvents{
		OnTurn: func(_ context.Context, ev agentloop.TurnEvent) {
			turnErr = ev.Err
			if ev.Response != nil {
				t.Error("expected nil response on error turn")
			}
		},
	}
	agent := &fakeAgent{errs: []error{errors.New("provider down")}}
	in := newRunInput(agent)
	in.Events = events
	e := New(Config{}, nil)
	res, err := e.Run(context.Background(), in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if turnErr == nil {
		t.Fatal("expected OnTurn with error")
	}
	if res.StopReason != agentloop.StopProviderError {
		t.Fatalf("StopReason = %q", res.StopReason)
	}
}
