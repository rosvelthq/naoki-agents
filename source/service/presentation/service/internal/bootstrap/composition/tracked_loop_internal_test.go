package composition

import (
	"context"
	"reflect"
	"testing"
	"time"

	"naokiagents/service/core/application/services/agentloop"
	agentloophatsu "naokiagents/service/core/application/services/agentloop/engines/hatsu"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/output"
)

// These tests exercise the composition helper itself, not the decorators it
// calls. Both decorators have their own batteries and both pass; what neither
// can see is whether this root wires them at all. That is the blind spot where
// a feature ends up implemented, tested, and never actually switched on.

type recordingLLM struct {
	calls int
	resp  output.LLMSendResponse
}

func (c *recordingLLM) Complete(context.Context, []output.LLMMessage, output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	return output.LLMCompleteResult{}, nil
}

func (c *recordingLLM) SendMessage(context.Context, []output.LLMMessage, []output.ToolSchema, output.LLMSendOptions) (output.LLMSendResponse, error) {
	c.calls++
	return c.resp, nil
}

func (c *recordingLLM) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }

func answeringLLM() *recordingLLM {
	return &recordingLLM{resp: output.LLMSendResponse{
		Content:      "listo",
		FinishReason: output.FinishStop,
		Usage: output.LLMTokenUsage{
			Model: "gemini-3.8-flash", PromptTokens: 9, CompletionTokens: 3, TotalTokens: 12,
		},
	}}
}

type countingRecorder struct{ got []output.LLMExchange }

func (r *countingRecorder) RecordExchange(_ context.Context, ex output.LLMExchange) error {
	r.got = append(r.got, ex)
	return nil
}

func chatRunInput(llm output.LLMClient) agentloop.RunInput {
	return agentloop.RunInput{
		Conversation: agentloop.Conversation{
			{Role: output.LLMRoleSystem, Content: "eres un agente"},
			{Role: output.LLMRoleUser, Content: "cambia el color del boton"},
		},
		LLMClient: llm,
		Usage: llmusage.Attribution{
			OrganizationID: "org-1",
			TurnKind:       llmusage.TurnKindChat,
			PlateKind:      llmusage.PlateThread,
			PlateID:        "thread-42",
			Model:          "gemini-3.8-flash",
		},
	}
}

func loopConfig() agentloophatsu.Config {
	return agentloophatsu.Config{Model: "gemini-3.8-flash", MaxIterations: 1}
}

func TestNewTrackedAgentLoopTracesWhenAStoreIsConfigured(t *testing.T) {
	rec := &countingRecorder{}
	llm := answeringLLM()

	// A nil usage repository makes TrackUsage return the engine untouched, so
	// this isolates the trace wiring without a metering fake.
	loop := newTrackedAgentLoop(loopConfig(), output.Discard, nil, nil, rec)

	if _, err := loop.Run(context.Background(), chatRunInput(llm)); err != nil {
		t.Fatalf("run: %v", err)
	}
	if llm.calls == 0 {
		t.Fatal("the engine never reached the provider; the fixture is wrong")
	}
	if len(rec.got) == 0 {
		t.Fatal("the loop called the provider and recorded no exchange: the trace is not wired here")
	}

	ex := rec.got[0]
	if ex.OrganizationID != "org-1" || ex.ThreadID != "thread-42" {
		t.Errorf("exchange reached the store unattributed: %+v", ex)
	}
	if ex.Content != "listo" {
		t.Errorf("content = %q, want the provider's answer", ex.Content)
	}
	// The system prompt is the field a thread cannot show and the reason this
	// feature exists; a trace missing it is a trace of nothing useful.
	if ex.SystemPrompt != "eres un agente" {
		t.Errorf("system prompt = %q, want the one the run actually used", ex.SystemPrompt)
	}
	if ex.ServedModel != "gemini-3.8-flash" {
		t.Errorf("served model = %q, want what the provider reported", ex.ServedModel)
	}
}

func TestNewTrackedAgentLoopWithoutAStoreWrapsNothing(t *testing.T) {
	loop := newTrackedAgentLoop(loopConfig(), output.Discard, nil, nil, nil)

	// Asserting "no rows written" would also pass for a decorator that builds
	// every payload and discards it. What makes tracing-off free is that no
	// wrapper exists, so the engine never finds a consumer to build one for.
	if got := reflect.TypeOf(loop); got != reflect.TypeOf(&agentloophatsu.Engine{}) {
		t.Fatalf("with no usage repo and no trace store the helper returned %s; want the bare engine", got)
	}
}

func TestNewTrackedAgentLoopMetersAndTracesTogether(t *testing.T) {
	rec := &countingRecorder{}
	usage := &countingUsageRepo{}
	llm := answeringLLM()

	loop := newTrackedAgentLoop(loopConfig(), output.Discard, usage, nil, rec)

	if _, err := loop.Run(context.Background(), chatRunInput(llm)); err != nil {
		t.Fatalf("run: %v", err)
	}
	// Both decorators are in the chain, so both must see the run. One of them
	// going quiet is how a nested decorator silently swallows the other's
	// callbacks — the failure this pins down.
	if len(rec.got) == 0 {
		t.Error("metering is wired but nothing was traced")
	}
	if usage.messages == 0 {
		t.Error("tracing is wired but nothing was metered")
	}
}

type countingUsageRepo struct {
	messages  int
	finalized int
}

func (r *countingUsageRepo) StartTurn(context.Context, llmusage.Attribution) (llmusage.Turn, error) {
	return llmusage.Turn{ID: "turn-1"}, nil
}

func (r *countingUsageRepo) RecordMessage(context.Context, llmusage.Message) error {
	r.messages++
	return nil
}

func (r *countingUsageRepo) FinalizeTurn(_ context.Context, in output.FinalizeTurnInput) (llmusage.Turn, llmusage.PlateTotals, error) {
	r.finalized++
	return llmusage.Turn{ID: in.TurnID}, llmusage.PlateTotals{}, nil
}

func (r *countingUsageRepo) SumPlate(context.Context, string, string, string, string) (llmusage.PlateTotals, error) {
	return llmusage.PlateTotals{}, nil
}

func (r *countingUsageRepo) SumOrganization(context.Context, string, string, time.Time, time.Time) (llmusage.PeriodTotals, error) {
	return llmusage.PeriodTotals{}, nil
}

func (r *countingUsageRepo) ListOpenTurns(context.Context, time.Time, int) ([]llmusage.Turn, error) {
	return nil, nil
}

func (r *countingUsageRepo) RecoverOpenTurns(context.Context, time.Time, int) (int, error) {
	return 0, nil
}
