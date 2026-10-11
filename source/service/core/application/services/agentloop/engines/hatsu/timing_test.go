package hatsu

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

// slowAgent burns a known amount of wall clock inside SendMessage so a turn's
// LLM time can be told apart from its tool time.
type slowAgent struct {
	delay     time.Duration
	responses []output.LLMSendResponse
	calls     int
}

func (a *slowAgent) SendMessage(_ context.Context, _ []output.LLMMessage,
	_ []output.ToolSchema, _ output.LLMSendOptions,
) (output.LLMSendResponse, error) {
	time.Sleep(a.delay)
	idx := a.calls
	a.calls++
	if idx < len(a.responses) {
		return a.responses[idx], nil
	}
	return output.LLMSendResponse{Content: "done", FinishReason: output.FinishStop}, nil
}

func (a *slowAgent) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }
func (a *slowAgent) Complete(context.Context, []output.LLMMessage, output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	return output.LLMCompleteResult{}, nil
}

func slowTool(name string, delay time.Duration) agentloop.Tool {
	return &fakeTool{name: name, exec: func(context.Context, output.LLMToolCall) (agentloop.ToolOutput, error) {
		time.Sleep(delay)
		return agentloop.ToolOutput{Content: "ok"}, nil
	}}
}

// A turn's wall clock has to be attributable, not guessed: the whole point of
// the split is answering "was it the model or our tools?" without a profiler.
func TestTurnEvent_SplitsLLMTimeFromToolTime(t *testing.T) {
	const llmDelay = 120 * time.Millisecond
	const toolDelay = 240 * time.Millisecond

	agent := &slowAgent{delay: llmDelay, responses: []output.LLMSendResponse{
		{
			ToolCalls: []output.LLMToolCall{{
				ID: "c1", Name: "slow", Arguments: json.RawMessage(`{}`),
			}},
			FinishReason: output.FinishToolUse,
		},
		{Content: "finished", FinishReason: output.FinishStop},
	}}

	var turns []agentloop.TurnEvent
	in := newRunInput(agent, slowTool("slow", toolDelay))
	in.Events = &agentloop.RunEvents{
		OnTurn: func(_ context.Context, ev agentloop.TurnEvent) { turns = append(turns, ev) },
	}

	if _, err := New(Config{MaxIterations: 5}, nil).Run(context.Background(), in); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(turns) != 2 {
		t.Fatalf("turns = %d, want 2", len(turns))
	}

	first := turns[0]
	if first.LLMElapsed < llmDelay {
		t.Errorf("iteration 1 LLMElapsed = %v, want >= %v", first.LLMElapsed, llmDelay)
	}
	if first.ToolsElapsed < toolDelay {
		t.Errorf("iteration 1 ToolsElapsed = %v, want >= %v", first.ToolsElapsed, toolDelay)
	}
	// The split must separate them, not report the whole turn twice.
	if first.LLMElapsed >= toolDelay {
		t.Errorf("LLMElapsed %v swallowed the tool time (%v)", first.LLMElapsed, toolDelay)
	}

	// A turn that calls no tools attributes everything to the model.
	second := turns[1]
	if second.ToolsElapsed != 0 {
		t.Errorf("turn without tool calls: ToolsElapsed = %v, want 0", second.ToolsElapsed)
	}
	if second.LLMElapsed < llmDelay {
		t.Errorf("turn without tool calls: LLMElapsed = %v, want >= %v", second.LLMElapsed, llmDelay)
	}
}

// Each iteration reports its own split, not a running total.
func TestTurnEvent_TimingResetsBetweenIterations(t *testing.T) {
	agent := &slowAgent{delay: 60 * time.Millisecond, responses: []output.LLMSendResponse{
		{ToolCalls: []output.LLMToolCall{{ID: "c1", Name: "slow", Arguments: json.RawMessage(`{}`)}}, FinishReason: output.FinishToolUse},
		{ToolCalls: []output.LLMToolCall{{ID: "c2", Name: "slow", Arguments: json.RawMessage(`{}`)}}, FinishReason: output.FinishToolUse},
		{Content: "bye", FinishReason: output.FinishStop},
	}}
	var turns []agentloop.TurnEvent
	in := newRunInput(agent, slowTool("slow", 80*time.Millisecond))
	in.Events = &agentloop.RunEvents{
		OnTurn: func(_ context.Context, ev agentloop.TurnEvent) { turns = append(turns, ev) },
	}
	if _, err := New(Config{MaxIterations: 5}, nil).Run(context.Background(), in); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(turns) != 3 {
		t.Fatalf("turns = %d, want 3", len(turns))
	}
	// Were the counters cumulative, iteration 3 would carry the first two.
	if turns[2].ToolsElapsed != 0 {
		t.Errorf("last turn ToolsElapsed = %v, want 0 (no tool calls)", turns[2].ToolsElapsed)
	}
	if turns[1].LLMElapsed > 2*turns[0].LLMElapsed {
		t.Errorf("LLMElapsed looks cumulative: %v then %v", turns[0].LLMElapsed, turns[1].LLMElapsed)
	}
}
