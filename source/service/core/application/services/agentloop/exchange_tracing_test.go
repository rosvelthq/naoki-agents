package agentloop_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/domain/llmusage"
	"naokiagents/service/core/ports/output"
)

var _ output.LLMExchangeRecorder = (*fakeExchangeRecorder)(nil)

type fakeExchangeRecorder struct {
	got     []output.LLMExchange
	ctxErrs []error
	// deadlines records whether each write arrived with a deadline attached.
	deadlines []bool
	err       error
}

func (f *fakeExchangeRecorder) RecordExchange(ctx context.Context, ex output.LLMExchange) error {
	f.got = append(f.got, ex)
	f.ctxErrs = append(f.ctxErrs, ctx.Err())
	_, ok := ctx.Deadline()
	f.deadlines = append(f.deadlines, ok)
	return f.err
}

// exchangeLoop is a loop that emits the exchanges it was given, if anything is
// listening. It mirrors what hatsu does: the payload is only assembled when a
// consumer exists.
type exchangeLoop struct {
	emit     []output.LLMExchange
	listened *bool
	result   agentloop.RunResult
	err      error
}

func (l *exchangeLoop) Run(ctx context.Context, in agentloop.RunInput) (agentloop.RunResult, error) {
	listening := in.Events != nil && in.Events.OnLLMExchange != nil
	if l.listened != nil {
		*l.listened = listening
	}
	if listening {
		for _, ex := range l.emit {
			in.Events.OnLLMExchange(ctx, ex)
		}
	}
	return l.result, l.err
}

func threadAttr() llmusage.Attribution {
	return llmusage.Attribution{
		OrganizationID: "org-1",
		TurnKind:       llmusage.TurnKindChat,
		PlateKind:      llmusage.PlateThread,
		PlateID:        "thread-7",
		Model:          "gemini-3.8-flash",
	}
}

func TestTraceExchangesNilRecorderReturnsInnerUntouched(t *testing.T) {
	t.Parallel()

	listened := false
	inner := &exchangeLoop{listened: &listened}

	wrapped := agentloop.TraceExchanges(inner, nil, nil)

	if wrapped != agentloop.AgentLoop(inner) {
		t.Fatalf("a nil recorder must return the inner loop itself, got %T", wrapped)
	}
	if _, err := wrapped.Run(context.Background(), agentloop.RunInput{}); err != nil {
		t.Fatalf("run: %v", err)
	}
	// This is the gate: with tracing off nothing is listening, so the engine
	// never assembles a payload. A wrapper that installed an inert callback
	// would pass a "no rows written" assertion and still pay the cost.
	if listened {
		t.Fatal("tracing off must leave OnLLMExchange nil so no payload is ever built")
	}
}

func TestTraceExchangesStampsThreadIdentity(t *testing.T) {
	t.Parallel()

	rec := &fakeExchangeRecorder{}
	started := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	inner := &exchangeLoop{emit: []output.LLMExchange{
		{Iteration: 1, Content: "primero", StartedAt: started},
		{Iteration: 2, Content: "segundo", StartedAt: started.Add(time.Second)},
	}}

	loop := agentloop.TraceExchanges(inner, rec, nil)
	if _, err := loop.Run(context.Background(), agentloop.RunInput{Usage: threadAttr()}); err != nil {
		t.Fatalf("run: %v", err)
	}

	if len(rec.got) != 2 {
		t.Fatalf("exchanges recorded = %d, want 2", len(rec.got))
	}
	for i, ex := range rec.got {
		if ex.OrganizationID != "org-1" {
			t.Errorf("exchange %d organization = %q, want org-1", i, ex.OrganizationID)
		}
		if ex.ThreadID != "thread-7" {
			t.Errorf("exchange %d thread = %q, want thread-7", i, ex.ThreadID)
		}
		if ex.TurnID == "" {
			t.Errorf("exchange %d has no correlation id", i)
		}
		if ex.RequestedModel != "gemini-3.8-flash" {
			t.Errorf("exchange %d requested model = %q, want the attributed model", i, ex.RequestedModel)
		}
	}
	// Both exchanges belong to one Run, so a reader can group them.
	if rec.got[0].TurnID != rec.got[1].TurnID {
		t.Errorf("exchanges of one run carry different correlation ids: %q vs %q",
			rec.got[0].TurnID, rec.got[1].TurnID)
	}
}

func TestTraceExchangesMintsOneIDPerRun(t *testing.T) {
	t.Parallel()

	rec := &fakeExchangeRecorder{}
	inner := &exchangeLoop{emit: []output.LLMExchange{{Iteration: 1}}}
	loop := agentloop.TraceExchanges(inner, rec, nil)

	for range 2 {
		if _, err := loop.Run(context.Background(), agentloop.RunInput{Usage: threadAttr()}); err != nil {
			t.Fatalf("run: %v", err)
		}
	}

	if len(rec.got) != 2 {
		t.Fatalf("exchanges recorded = %d, want 2", len(rec.got))
	}
	if rec.got[0].TurnID == rec.got[1].TurnID {
		t.Fatalf("two separate runs share correlation id %q; traces of different turns would merge",
			rec.got[0].TurnID)
	}
}

func TestTraceExchangesThreadIDOnlyForThreadPlates(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name      string
		plateKind string
		plateID   string
		want      string
	}{
		{"thread", llmusage.PlateThread, "thread-7", "thread-7"},
		{"ticket", llmusage.PlateTicket, "ticket-9", ""},
		{"job", llmusage.PlateJob, "job-3", ""},
		{"unknown", llmusage.PlateUnknown, "whatever", ""},
		{"unattributed", "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			rec := &fakeExchangeRecorder{}
			inner := &exchangeLoop{emit: []output.LLMExchange{{Iteration: 1}}}
			loop := agentloop.TraceExchanges(inner, rec, nil)

			_, err := loop.Run(context.Background(), agentloop.RunInput{
				Usage: llmusage.Attribution{
					OrganizationID: "org-1",
					PlateKind:      tc.plateKind,
					PlateID:        tc.plateID,
				},
			})
			if err != nil {
				t.Fatalf("run: %v", err)
			}
			if len(rec.got) != 1 {
				t.Fatalf("exchanges recorded = %d, want 1", len(rec.got))
			}
			if got := rec.got[0].ThreadID; got != tc.want {
				t.Errorf("thread id = %q, want %q: a %s plate is not a thread",
					got, tc.want, tc.plateKind)
			}
		})
	}
}

func TestTraceExchangesClipsFreeText(t *testing.T) {
	t.Parallel()

	const cap = 64 * 1024
	huge := strings.Repeat("a", cap+500)

	rec := &fakeExchangeRecorder{}
	inner := &exchangeLoop{emit: []output.LLMExchange{{
		Iteration:        1,
		SystemPrompt:     huge,
		Content:          huge,
		ReasoningContent: huge,
		Error:            huge,
	}}}
	loop := agentloop.TraceExchanges(inner, rec, nil)
	if _, err := loop.Run(context.Background(), agentloop.RunInput{Usage: threadAttr()}); err != nil {
		t.Fatalf("run: %v", err)
	}

	ex := rec.got[0]
	for name, got := range map[string]string{
		"system prompt": ex.SystemPrompt,
		"content":       ex.Content,
		"reasoning":     ex.ReasoningContent,
		"error":         ex.Error,
	} {
		if len(got) >= len(huge) {
			t.Errorf("%s was not clipped: %d bytes", name, len(got))
		}
		if !strings.Contains(got, "truncated") {
			t.Errorf("%s was clipped without marking the cut", name)
		}
	}
}

func TestTraceExchangesClipsOnRuneBoundary(t *testing.T) {
	t.Parallel()

	const cap = 64 * 1024
	// A three-byte rune is the case that actually bites: 65536 is not a
	// multiple of 3, so a naive s[:cap] lands on a continuation byte and
	// stores invalid UTF-8, which Postgres refuses outright. A two-byte rune
	// divides the cap evenly and the bug hides behind it.
	huge := strings.Repeat("あ", cap)
	if utf8RuneStartByte(huge[cap]) {
		t.Fatalf("fixture is wrong: byte %d already starts a rune, so the cut cannot land mid-rune", cap)
	}

	rec := &fakeExchangeRecorder{}
	inner := &exchangeLoop{emit: []output.LLMExchange{{Iteration: 1, Content: huge}}}
	loop := agentloop.TraceExchanges(inner, rec, nil)
	if _, err := loop.Run(context.Background(), agentloop.RunInput{Usage: threadAttr()}); err != nil {
		t.Fatalf("run: %v", err)
	}

	if got := rec.got[0].Content; !utf8.ValidString(got) {
		t.Fatalf("clipped content is not valid UTF-8 (%d bytes)", len(got))
	}
}

// utf8RuneStartByte reports whether b begins a rune. The fixture above asserts
// with it that the cut really lands mid-rune, so this test cannot quietly stop
// exercising the boundary it exists for.
func utf8RuneStartByte(b byte) bool { return b&0xC0 != 0x80 }

func TestTraceExchangesLeavesSmallTextIntact(t *testing.T) {
	t.Parallel()

	rec := &fakeExchangeRecorder{}
	inner := &exchangeLoop{emit: []output.LLMExchange{{
		Iteration: 1, Content: "respuesta corta", SystemPrompt: "eres un agente",
	}}}
	loop := agentloop.TraceExchanges(inner, rec, nil)
	if _, err := loop.Run(context.Background(), agentloop.RunInput{Usage: threadAttr()}); err != nil {
		t.Fatalf("run: %v", err)
	}

	if got := rec.got[0].Content; got != "respuesta corta" {
		t.Errorf("content = %q, want it untouched", got)
	}
	if got := rec.got[0].SystemPrompt; got != "eres un agente" {
		t.Errorf("system prompt = %q, want it untouched", got)
	}
}

func TestTraceExchangesSurvivesRecorderFailure(t *testing.T) {
	t.Parallel()

	rec := &fakeExchangeRecorder{err: errors.New("trace store down")}
	inner := &exchangeLoop{
		emit:   []output.LLMExchange{{Iteration: 1}, {Iteration: 2}},
		result: agentloop.RunResult{StopReason: agentloop.StopDone, FinalMessage: "listo"},
	}
	loop := agentloop.TraceExchanges(inner, rec, nil)

	result, err := loop.Run(context.Background(), agentloop.RunInput{Usage: threadAttr()})
	if err != nil {
		t.Fatalf("a failing trace must not fail the run: %v", err)
	}
	if result.StopReason != agentloop.StopDone || result.FinalMessage != "listo" {
		t.Fatalf("result was altered by the trace: %+v", result)
	}
	// And the second exchange is still attempted after the first failed.
	if len(rec.got) != 2 {
		t.Fatalf("exchanges attempted = %d, want 2", len(rec.got))
	}
}

func TestTraceExchangesWritesOutsideRunCancellation(t *testing.T) {
	t.Parallel()

	rec := &fakeExchangeRecorder{}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	inner := &exchangeLoop{emit: []output.LLMExchange{{Iteration: 1}}}
	loop := agentloop.TraceExchanges(inner, rec, nil)
	if _, err := loop.Run(ctx, agentloop.RunInput{Usage: threadAttr()}); err != nil {
		t.Fatalf("run: %v", err)
	}

	if len(rec.ctxErrs) != 1 {
		t.Fatalf("writes attempted = %d, want 1", len(rec.ctxErrs))
	}
	// The cancelled run is exactly the one whose trace is worth reading.
	if rec.ctxErrs[0] != nil {
		t.Errorf("write context carried the run's cancellation: %v", rec.ctxErrs[0])
	}
	if !rec.deadlines[0] {
		t.Error("write context had no deadline; a stalled trace store would stall the loop")
	}
}

func TestTraceExchangesChainsAnExistingConsumer(t *testing.T) {
	t.Parallel()

	rec := &fakeExchangeRecorder{}
	seen := 0
	inner := &exchangeLoop{emit: []output.LLMExchange{{Iteration: 1, Content: "x"}}}

	loop := agentloop.TraceExchanges(inner, rec, nil)
	_, err := loop.Run(context.Background(), agentloop.RunInput{
		Usage: threadAttr(),
		Events: &agentloop.RunEvents{
			OnLLMExchange: func(_ context.Context, ex output.LLMExchange) {
				seen++
				if ex.ThreadID != "thread-7" {
					t.Errorf("downstream consumer saw an unstamped exchange: %+v", ex)
				}
			},
		},
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if seen != 1 {
		t.Fatalf("downstream consumer called %d times, want 1", seen)
	}
}

func TestTraceExchangesPreservesOtherEvents(t *testing.T) {
	t.Parallel()

	// A decorator that rebuilds RunEvents field by field drops whatever it
	// forgot to list. This asserts the forwarding is wholesale.
	calls := map[string]int{}
	events := &agentloop.RunEvents{
		OnConversationAppend: func(context.Context, output.LLMMessage) error {
			calls["append"]++
			return nil
		},
		OnContentDelta:      func(context.Context, string) { calls["delta"]++ },
		OnTurn:              func(context.Context, agentloop.TurnEvent) { calls["turn"]++ },
		OnToolCallAnnounced: func(context.Context, string, string) { calls["announced"]++ },
		OnToolCall:          func(context.Context, agentloop.ToolCallEvent) { calls["call"]++ },
		OnToolResult:        func(context.Context, agentloop.ToolResultEvent) { calls["result"]++ },
		OnFinished:          func(context.Context, agentloop.RunResult) { calls["finished"]++ },
		PullInboundMessages: func(context.Context) ([]output.LLMMessage, error) {
			calls["pull"]++
			return nil, nil
		},
	}

	rec := &fakeExchangeRecorder{}
	loop := agentloop.TraceExchanges(allEventsLoop{}, rec, nil)
	if _, err := loop.Run(context.Background(), agentloop.RunInput{Usage: threadAttr(), Events: events}); err != nil {
		t.Fatalf("run: %v", err)
	}

	for _, name := range []string{"append", "delta", "turn", "announced", "call", "result", "finished", "pull"} {
		if calls[name] == 0 {
			t.Errorf("%s was not forwarded through the trace decorator", name)
		}
	}
}

// allEventsLoop fires every callback once so a dropped field shows up.
type allEventsLoop struct{}

func (allEventsLoop) Run(ctx context.Context, in agentloop.RunInput) (agentloop.RunResult, error) {
	e := in.Events
	if e == nil {
		return agentloop.RunResult{}, nil
	}
	if e.OnConversationAppend != nil {
		_ = e.OnConversationAppend(ctx, output.LLMMessage{})
	}
	if e.OnContentDelta != nil {
		e.OnContentDelta(ctx, "d")
	}
	if e.OnTurn != nil {
		e.OnTurn(ctx, agentloop.TurnEvent{Iteration: 1})
	}
	if e.OnToolCallAnnounced != nil {
		e.OnToolCallAnnounced(ctx, "id", "name")
	}
	if e.OnToolCall != nil {
		e.OnToolCall(ctx, agentloop.ToolCallEvent{})
	}
	if e.OnToolResult != nil {
		e.OnToolResult(ctx, agentloop.ToolResultEvent{})
	}
	if e.PullInboundMessages != nil {
		_, _ = e.PullInboundMessages(ctx)
	}
	if e.OnLLMExchange != nil {
		e.OnLLMExchange(ctx, output.LLMExchange{Iteration: 1})
	}
	if e.OnFinished != nil {
		e.OnFinished(ctx, agentloop.RunResult{})
	}
	return agentloop.RunResult{}, nil
}

func TestTraceExchangesFillsAStartTimeWhenTheEngineDidNot(t *testing.T) {
	t.Parallel()

	rec := &fakeExchangeRecorder{}
	inner := &exchangeLoop{emit: []output.LLMExchange{{Iteration: 1}}}
	loop := agentloop.TraceExchanges(inner, rec, nil)
	if _, err := loop.Run(context.Background(), agentloop.RunInput{Usage: threadAttr()}); err != nil {
		t.Fatalf("run: %v", err)
	}

	// expires_at is derived from StartedAt downstream; a zero time would make
	// the row either immortal or already dead depending on the retention sign.
	if rec.got[0].StartedAt.IsZero() {
		t.Fatal("exchange reached the recorder without a start time")
	}
}

func TestTraceExchangesKeepsTheEnginesStartTime(t *testing.T) {
	t.Parallel()

	rec := &fakeExchangeRecorder{}
	started := time.Date(2026, 10, 1, 9, 30, 0, 0, time.UTC)
	inner := &exchangeLoop{emit: []output.LLMExchange{{Iteration: 1, StartedAt: started}}}
	loop := agentloop.TraceExchanges(inner, rec, nil)
	if _, err := loop.Run(context.Background(), agentloop.RunInput{Usage: threadAttr()}); err != nil {
		t.Fatalf("run: %v", err)
	}

	if !rec.got[0].StartedAt.Equal(started) {
		t.Fatalf("start time = %v, want the engine's %v", rec.got[0].StartedAt, started)
	}
}

func TestTraceExchangesKeepsTheEnginesRequestedModel(t *testing.T) {
	t.Parallel()

	rec := &fakeExchangeRecorder{}
	inner := &exchangeLoop{emit: []output.LLMExchange{{Iteration: 1, RequestedModel: "deepseek-v4-flash"}}}
	loop := agentloop.TraceExchanges(inner, rec, nil)
	if _, err := loop.Run(context.Background(), agentloop.RunInput{Usage: threadAttr()}); err != nil {
		t.Fatalf("run: %v", err)
	}

	// The engine knows the model it actually configured; the attribution is
	// only the fallback for loops that never set one.
	if got := rec.got[0].RequestedModel; got != "deepseek-v4-flash" {
		t.Fatalf("requested model = %q, want the engine's", got)
	}
}

func TestTraceExchangesPanicsOnNilInner(t *testing.T) {
	t.Parallel()

	defer func() {
		if recover() == nil {
			t.Fatal("wrapping a nil loop must panic at construction, not at the first run")
		}
	}()
	_ = agentloop.TraceExchanges(nil, &fakeExchangeRecorder{}, nil)
}
