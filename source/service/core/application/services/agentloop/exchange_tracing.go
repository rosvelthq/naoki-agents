package agentloop

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"time"

	"naokiagents/service/core/domain/llmusage"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

const (
	// recordExchangeTimeout bounds one trace write. The loop records
	// synchronously — it keeps the exchanges of a run in order and makes the
	// decorator testable without goroutine choreography — so the only thing
	// standing between a stalled trace store and a stalled agent run is this
	// deadline. A write that misses it is logged and dropped: a trace is worth
	// less than the run it is tracing.
	recordExchangeTimeout = 2 * time.Second

	// maxTracedTextBytes caps each free-text field independently. A system
	// prompt grows with the skills in play and a model answer is whatever the
	// model felt like writing; neither has a bound the provider promises, and
	// an unbounded trace row is how a debugging aid becomes an outage. The cap
	// is generous enough that truncation is the exception, and truncation is
	// marked so a reader never mistakes a cut answer for a short one.
	maxTracedTextBytes = 64 * 1024

	truncationMarker = "\n…[naoki: truncated]"
)

// TraceExchanges wraps an AgentLoop so every provider call is recorded for
// traceability: what the model was asked and what it answered, including the
// parts the thread never shows.
//
// Why this exists: a thread records what the agent decided. When a run goes
// wrong, a bad answer, a prompt that lost a tool, a model substituted upstream
// and a provider refusal all look identical from the thread. The exchange is
// the difference.
//
// Gating is by construction, not by a flag read at runtime: a nil recorder
// returns the inner loop untouched, so a deployment with tracing off runs the
// original loop with no wrapper, no callback installed, and therefore no
// payload ever assembled (the engine only builds an exchange when something is
// listening). "Off" costs nothing, which is what makes it safe to leave off in
// the environments where this material must not be kept.
func TraceExchanges(inner AgentLoop, recorder output.LLMExchangeRecorder, logger output.Logger) AgentLoop {
	if inner == nil {
		panic("agentloop: TraceExchanges requires an inner loop")
	}
	if recorder == nil {
		return inner
	}
	if logger == nil {
		logger = output.Discard
	}
	return &exchangeTracedLoop{inner: inner, recorder: recorder, logger: logger}
}

type exchangeTracedLoop struct {
	inner    AgentLoop
	recorder output.LLMExchangeRecorder
	logger   output.Logger
}

func (t *exchangeTracedLoop) Run(ctx context.Context, in RunInput) (RunResult, error) {
	attr := llmusage.NormalizeAttribution(in.Usage)

	// One correlation id per Run, minted here. The usage turn id cannot serve:
	// it is created by TrackUsage and only surfaces in the result, long after
	// the first exchange has to be written. What this id promises is narrower
	// and enough — the exchanges carrying it are the exchanges of one turn.
	turnID := newTraceTurnID()

	// A thread id only means something when the plate *is* a thread. Ticket and
	// job runs have a plate too, and writing it into thread_id would invent a
	// thread that does not exist.
	threadID := ""
	if attr.PlateKind == llmusage.PlateThread {
		threadID = attr.PlateID
	}

	orig := in.Events
	if orig == nil {
		orig = &RunEvents{}
	}
	// Copied whole, then one field overridden: a decorator that enumerates the
	// fields it forwards silently drops every field added after it was written.
	cloned := *orig
	cloned.OnLLMExchange = func(c context.Context, ex output.LLMExchange) {
		ex.OrganizationID = attr.OrganizationID
		ex.ThreadID = threadID
		ex.TurnID = turnID
		if ex.RequestedModel == "" {
			ex.RequestedModel = attr.Model
		}
		if ex.StartedAt.IsZero() {
			ex.StartedAt = time.Now().UTC()
		}
		ex.SystemPrompt = clipTracedText(ex.SystemPrompt)
		ex.Content = clipTracedText(ex.Content)
		ex.ReasoningContent = clipTracedText(ex.ReasoningContent)
		ex.Error = clipTracedText(ex.Error)

		t.record(c, ex)

		if orig.OnLLMExchange != nil {
			orig.OnLLMExchange(c, ex)
		}
	}
	in.Events = &cloned

	return t.inner.Run(ctx, in)
}

// record writes one exchange outside the run's cancellation. A run that was
// cancelled or timed out is precisely the run whose trace is worth reading, so
// the write must not be cancelled along with it.
func (t *exchangeTracedLoop) record(ctx context.Context, ex output.LLMExchange) {
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordExchangeTimeout)
	defer cancel()

	if err := t.recorder.RecordExchange(writeCtx, ex); err != nil {
		t.logger.Log(domainlog.NewError("agentloop: llm exchange trace failed",
			domainlog.Fields(
				"turn_id", ex.TurnID,
				"thread_id", ex.ThreadID,
				"iteration", ex.Iteration,
				"organization_id", ex.OrganizationID,
				"err", err.Error(),
			)))
	}
}

// clipTracedText bounds one free-text field, marking the cut.
//
// The bound is on bytes because the storage limit is in bytes, and the cut is
// taken on a rune boundary because a row of invalid UTF-8 is a row Postgres
// refuses — a trace that fails to store explains nothing.
func clipTracedText(s string) string {
	if len(s) <= maxTracedTextBytes {
		return s
	}
	cut := maxTracedTextBytes
	for cut > 0 && !utf8RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + truncationMarker
}

// utf8RuneStart reports whether b begins a rune (i.e. is not a continuation byte).
func utf8RuneStart(b byte) bool {
	return b&0xC0 != 0x80
}

func newTraceTurnID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		// A trace without a correlation id is still a trace; a run that fails
		// because the trace could not name itself is not acceptable.
		return ""
	}
	return hex.EncodeToString(b[:])
}
