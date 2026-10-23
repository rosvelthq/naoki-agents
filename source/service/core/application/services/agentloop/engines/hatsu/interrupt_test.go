package hatsu

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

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

func TestRun_InterruptCheckHasDeadline(t *testing.T) {
	bounded := false
	s := &loopState{cfg: Config{InterruptPollEvery: time.Millisecond}, logger: output.Discard,
		events: &agentloop.RunEvents{ShouldStop: func(ctx context.Context) (bool, error) {
			_, bounded = ctx.Deadline()
			if bounded {
				<-ctx.Done()
			}
			return false, ctx.Err()
		}},
	}
	if s.shouldStop(context.Background()) || !bounded {
		t.Fatal("interrupt check must be bounded and fail open on timeout")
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

// slowAgent is one long LLM call: it answers after 3 s unless its context ends.
type slowAgent struct{ started chan struct{} }

func (a *slowAgent) SendMessage(ctx context.Context, _ []output.LLMMessage, _ []output.ToolSchema, _ output.LLMSendOptions) (output.LLMSendResponse, error) {
	close(a.started)
	select {
	case <-ctx.Done():
		return output.LLMSendResponse{}, ctx.Err()
	case <-time.After(3 * time.Second):
		return output.LLMSendResponse{Content: "the whole essay", FinishReason: output.FinishStop}, nil
	}
}
func (*slowAgent) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }
func (*slowAgent) Complete(context.Context, []output.LLMMessage, output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	return output.LLMCompleteResult{}, nil
}

// An interrupt that reached another replica stops a turn mid-call, not at the
// next iteration: a response without tools has none (stage, 2026-10-05: Stop
// let a whole essay finish).
func TestRun_InterruptFromAnotherReplicaCutsTheLLMCall(t *testing.T) {
	agent := &slowAgent{started: make(chan struct{})}
	in := newRunInput(agent)
	in.Events = &agentloop.RunEvents{ShouldStop: func(context.Context) (bool, error) {
		select {
		case <-agent.started:
			return true, nil // requested while the call is in flight
		default:
			return false, nil
		}
	}}

	t0 := time.Now()
	res, err := New(Config{InterruptPollEvery: 20 * time.Millisecond}, nil).Run(context.Background(), in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.StopReason != agentloop.StopInterrupted {
		t.Fatalf("StopReason = %q, want INTERRUPTED", res.StopReason)
	}
	if d := time.Since(t0); d > time.Second {
		t.Fatalf("stopped after %s; the call should be cut within a few polls", d)
	}
}
