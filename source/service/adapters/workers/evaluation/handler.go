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

	"naokiagents/service/adapters/workers"
	"naokiagents/service/core/application/tracing"
	applyevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/apply"
	processevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/process"
	publishevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/publish"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

// Handler runs the EVALUATION pipeline for a single claimed job.
type Handler struct {
	process *processevaluation.UseCase
	apply   *applyevaluation.UseCase
	publish *publishevaluation.UseCase
	log     output.Logger
}

// New constructs the handler. All three use cases are required.
func New(
	process *processevaluation.UseCase,
	apply *applyevaluation.UseCase,
	publish *publishevaluation.UseCase,
) *Handler {
	return &Handler{process: process, apply: apply, publish: publish}
}

// WithLogger sets the base logger for correlation output.
func (h *Handler) WithLogger(l output.Logger) *Handler {
	if l != nil {
		h.log = l
	}
	return h
}

func (h *Handler) svcLog() output.Logger {
	if h.log != nil {
		return h.log
	}
	return output.Discard
}

var _ workers.Handler = (*Handler)(nil)

// Kind reports the queue kind this handler serves.
func (Handler) Kind() job.Kind { return job.KindEvaluation }

// Handle executes process → apply → publish, mapping each failure to a
// result the pool can persist:
//
//   - process failure   → return (zero, err). The pool decides retry vs
//     Failed based on [workers.IsCrashClass].
//   - apply / publish failure → classified by [workers.FromEvaluationErrors]
//     (FAILED or UNWORKABLE); apply already landed so we do not retry.
func (h *Handler) Handle(ctx context.Context, j job.Job) (workers.HandlerResult, error) {
	ctx = tracing.WithLabels(ctx, "context", "job", "phase", "claim")
	ctx = tracing.WithFields(ctx,
		"job_id", j.ID,
		"kind", string(j.Kind),
		"attempt", j.Attempt,
	)
	pipe := tracing.LoggerFromContext(ctx, h.svcLog())
	pipe.Log(domainlog.NewDebug("evaluation: job claimed"))

	payload, err := processevaluation.DecodePayload(j.Payload)
	if err != nil {
		return workers.HandlerResult{Status: job.StatusFailed, Note: fmt.Sprintf("payload: %v", err)}, nil
	}
	result, err := h.process.Execute(ctx, processevaluation.Command{
		JobID:     j.ID,
		TicketIDs: payload.Tickets,
	})
	if err != nil {
		return workers.HandlerResult{}, err
	}

	var applyErr, pubErr error
	if _, applyErr = h.apply.Execute(ctx, applyevaluation.Command{JobID: j.ID, Result: result}); applyErr != nil {
		// fall through to mapper
	}
	if applyErr == nil {
		_, pubErr = h.publish.Execute(ctx, publishevaluation.Command{JobID: j.ID, Result: result})
	}

	status, note := workers.FromEvaluationErrors(applyErr, pubErr)
	return workers.HandlerResult{Status: status, Note: note}, nil
}
