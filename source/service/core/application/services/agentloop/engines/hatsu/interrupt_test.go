package hatsu

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/ports/output"
)

// toolRound keeps the loop going: a call to a plain tool, never terminal.
func toolRound(id string) output.LLMSendResponse {
	return output.LLMSendResponse{
		ToolCalls:    []output.LLMToolCall{{ID: id, Name: "read_file", Arguments: json.RawMessage(`{}`)}},
		FinishReason: output.FinishToolUse,
	}
}

func TestRun_ShouldStopEndsTheTurnBetweenIterations(t *testing.T) {
	agent := &fakeAgent{responses: []output.LLMSendResponse{toolRound("c1"), toolRound("c2"), toolRound("c3")}}
	checks := 0
	in := newRunInput(agent, &fakeTool{name: "read_file"})
	in.Events = &agentloop.RunEvents{ShouldStop: func(context.Context) (bool, error) {
		checks++
		return checks >= 2, nil // the interrupt lands after the first iteration
	}}

	res, err := New(Config{MaxIterations: 10}, nil).Run(context.Background(), in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.StopReason != agentloop.StopInterrupted {
		t.Fatalf("StopReason = %q, want INTERRUPTED", res.StopReason)
	}
	if agent.calls != 1 {
		t.Fatalf("LLM calls = %d, want 1 (stopped before the second)", agent.calls)
	}
}

func TestRun_ShouldStopErrorDoesNotEndTheTurn(t *testing.T) {
	agent := &fakeAgent{responses: []output.LLMSendResponse{{Content: "done", FinishReason: output.FinishStop}}}
	in := newRunInput(agent)
	in.Events = &agentloop.RunEvents{ShouldStop: func(context.Context) (bool, error) {
		return false, errors.New("db blip")
	}}

	res, err := New(Config{}, nil).Run(context.Background(), in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.StopReason != agentloop.StopDone {
		t.Fatalf("StopReason = %q, want DONE (a failed check is not an interrupt)", res.StopReason)
	}
}

// An interrupt cancels the LLM call on the replica running the turn; the
// provider error that follows must be reported as the interrupt it was (E4).
func TestRun_InterruptDuringLLMCallIsInterruptedNotProviderError(t *testing.T) {
	agent := &fakeAgent{errs: []error{output.ErrLLMPermanent}}
	interrupted := false
	in := newRunInput(agent)
	in.Events = &agentloop.RunEvents{
		ShouldStop: func(context.Context) (bool, error) { return interrupted, nil },
		OnTurn: func(context.Context, agentloop.TurnEvent) {
			interrupted = true // the request arrives while the call is in flight
		},
	}

	res, err := New(Config{}, nil).Run(context.Background(), in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.StopReason != agentloop.StopInterrupted {
		t.Fatalf("StopReason = %q, want INTERRUPTED, not PROVIDER_ERROR", res.StopReason)
	}
}
