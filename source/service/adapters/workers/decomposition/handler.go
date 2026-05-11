// Package decomposition is the driving adapter that turns a queued
// DECOMPOSITION [job.Job] into a run of the decomposition pipeline:
// one LLM call (process) followed by atomic persistence + per-child
// EVALUATION enqueue (apply).
//
// Mirrors adapters/workers/evaluation, with two structural differences:
//
//   - There is no publish step in v1 (no tracker comment on a split).
//   - There is no reaper: DECOMPOSITION uses no container and no
//     workspace, so there is nothing to leak. The evaluation reaper
//     model does not apply.
//
// Spec: .context/plan/IP-184/22-flow-workers/04-decomposition-worker.md
package decomposition

import (
	"context"
	"fmt"

	applydecomposition "naokiagents/service/core/application/usecases/tickets/decomposition/apply"
	processdecomposition "naokiagents/service/core/application/usecases/tickets/decomposition/process"
	"naokiagents/service/core/domain/job"

	"naokiagents/service/adapters/workers"
)

// Handler runs the DECOMPOSITION pipeline for a single claimed job.
type Handler struct {
	process *processdecomposition.UseCase
	apply   *applydecomposition.UseCase
}

// New constructs the handler. Both use cases are required.
func New(process *processdecomposition.UseCase, apply *applydecomposition.UseCase) *Handler {
	return &Handler{process: process, apply: apply}
}

var _ workers.Handler = (*Handler)(nil)

// Kind reports the queue kind this handler serves.
func (Handler) Kind() job.Kind { return job.KindDecomposition }

// Handle executes process → apply, mapping each failure to a result the
// pool can persist:
//
//   - bad payload         → terminal Failed ("payload: …"); a malformed
//     queue row cannot be fixed by retrying.
//   - process failure     → return (zero, err); pool decides retry vs
//     Failed via [workers.IsCrashClass] (LLM transport errors retry,
//     model-output validation errors land terminal Failed).
//   - apply failure       → terminal Failed ("apply: …"). Re-running
//     would risk duplicate child tickets / duplicate enqueues since
//     neither side has compensation.
//   - depth exceeded      → terminal Succeeded ("depth_exceeded"). The
//     audit row records the refusal; the queue row is not Failed
//     because nothing is *broken* — the agent simply cannot decompose
//     further.
func (h *Handler) Handle(ctx context.Context, j job.Job) (workers.HandlerResult, error) {
	payload, err := processdecomposition.DecodePayload(j.Payload)
	if err != nil {
		return workers.HandlerResult{Status: job.LogStatusFailed, Note: fmt.Sprintf("payload: %v", err)}, nil
	}

	result, err := h.process.Execute(ctx, processdecomposition.Command{
		JobID:         j.ID,
		TicketID:      payload.TicketID,
		EvaluationRef: payload.EvaluationRef,
	})
	if err != nil {
		// Crash-class (LLM transport) is retried by the pool. Model
		// validation failures (bad JSON, out-of-range count) are not
		// crash-class — pool will land them as Failed.
		return workers.HandlerResult{}, err
	}

	resp, err := h.apply.Execute(ctx, applydecomposition.Command{JobID: j.ID, Result: result})
	if err != nil {
		return workers.HandlerResult{Status: job.LogStatusFailed, Note: fmt.Sprintf("apply: %v", err)}, nil
	}
	if resp.DepthExceeded {
		return workers.HandlerResult{Status: job.LogStatusSucceeded, Note: applydecomposition.DepthExceededNote}, nil
	}
	return workers.HandlerResult{Status: job.LogStatusSucceeded}, nil
}
