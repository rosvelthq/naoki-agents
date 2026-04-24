// Package evaluation is the driving adapter that turns a queued
// EVALUATION [job.Job] into a run of the evaluation pipeline.
//
// It composes three use cases — process → apply → publish — and maps
// each failure mode onto a [workers.HandlerResult] the pool can
// translate into a terminal row. Business logic (what an evaluation
// does) lives in the use cases; this package is pure orchestration so
// presentation can stay a wiring layer.
package evaluation

import (
	"context"
	"fmt"

	applyevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/apply"
	processevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/process"
	publishevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/publish"
	"naokiagents/service/core/domain/job"

	"naokiagents/service/adapters/workers"
)

// Handler runs the EVALUATION pipeline for a single claimed job.
type Handler struct {
	process *processevaluation.UseCase
	apply   *applyevaluation.UseCase
	publish *publishevaluation.UseCase
}

// New constructs the handler. All three use cases are required.
func New(
	process *processevaluation.UseCase,
	apply *applyevaluation.UseCase,
	publish *publishevaluation.UseCase,
) *Handler {
	return &Handler{process: process, apply: apply, publish: publish}
}

var _ workers.Handler = (*Handler)(nil)

// Kind reports the queue kind this handler serves.
func (Handler) Kind() job.Kind { return job.KindEvaluation }

// Handle executes process → apply → publish, mapping each failure to a
// result the pool can persist:
//
//   - process failure   → return (zero, err). The pool decides retry vs
//     Failed based on [workers.IsCrashClass].
//   - apply failure     → Failed with "apply: <reason>". Re-running
//     would duplicate the follow-up enqueue since neither side has
//     compensation, so we DO NOT retry.
//   - publish failure   → Succeeded with "publish: <reason>". The
//     marker-idempotency in publish means a retry won't duplicate the
//     comment; apply already landed so the row is terminal Succeeded
//     with a note for observability.
func (h *Handler) Handle(ctx context.Context, j job.Job) (workers.HandlerResult, error) {
	payload, err := processevaluation.DecodePayload(j.Payload)
	if err != nil {
		// Bad payload is a permanent, programmer-visible error — retries
		// cannot fix a malformed JSON body. Terminal Failed with the
		// parse error in the note.
		return workers.HandlerResult{Status: job.StatusFailed, Note: fmt.Sprintf("payload: %v", err)}, nil
	}
	result, err := h.process.Execute(ctx, processevaluation.Command{
		JobID:     j.ID,
		TicketIDs: payload.Tickets,
	})
	if err != nil {
		return workers.HandlerResult{}, err
	}
	if _, err := h.apply.Execute(ctx, applyevaluation.Command{JobID: j.ID, Result: result}); err != nil {
		return workers.HandlerResult{Status: job.StatusFailed, Note: fmt.Sprintf("apply: %v", err)}, nil
	}
	if _, err := h.publish.Execute(ctx, publishevaluation.Command{JobID: j.ID, Result: result}); err != nil {
		return workers.HandlerResult{Status: job.StatusSucceeded, Note: fmt.Sprintf("publish: %v", err)}, nil
	}
	return workers.HandlerResult{Status: job.StatusSucceeded}, nil
}
