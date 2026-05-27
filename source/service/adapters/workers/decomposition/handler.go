// Package decomposition is the driving adapter that turns a queued
// DECOMPOSITION [job.Job] into a run of the decomposition pipeline:
// one LLM call (process) followed by atomic persistence + per-child
// EVALUATION enqueue (apply).
//
// Mirrors adapters/workers/evaluation, with two structural differences:
//
//   - There is no publish step in v1 (no tracker comment on a split).
//   - There is no reaper: DECOMPOSITION uses no environment and no
//     workspace, so there is nothing to leak. The evaluation reaper
//     model does not apply.
//
// Spec: .context/plan/IP-184/22-flow-workers/04-decomposition-worker.md
package decomposition

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	applydecomposition "naokiagents/service/core/application/usecases/tickets/decomposition/apply"
	processdecomposition "naokiagents/service/core/application/usecases/tickets/decomposition/process"
	"naokiagents/service/core/domain/job"
)

// Handler runs the DECOMPOSITION pipeline for a single claimed job.
type Handler struct {
	process *processdecomposition.UseCase
	apply   *applydecomposition.UseCase
}

func New(
	process *processdecomposition.UseCase,
	apply *applydecomposition.UseCase,
) *Handler {
	return &Handler{
		process: process,
		apply:   apply,
	}
}

var _ interfaces.WorkerHandler = (*Handler)(nil)

// Kind reports the queue kind this handler serves.
func (Handler) Kind() job.Kind { return job.KindDecomposition }

func (h *Handler) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	return interfaces.WorkerReadyResult{Pass: true}, nil
}

func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	payload, err := processdecomposition.DecodePayload(j.Payload)

	if err != nil {
		return interfaces.WorkerHandlerResult{Status: job.LogStatusFailed, Note: fmt.Sprintf("payload: %v", err)}, nil
	}

	procCmd := processdecomposition.Command{
		JobID: j.ID, TicketID: payload.TicketID, EvaluationRef: payload.EvaluationRef,
	}
	result, err := h.process.Execute(ctx, procCmd)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}

	resp, err := h.apply.Execute(ctx, applydecomposition.Command{JobID: j.ID, Result: result})
	if err != nil {
		return interfaces.WorkerHandlerResult{Status: job.LogStatusFailed, Note: fmt.Sprintf("apply: %v", err)}, nil
	}
	if resp.DepthExceeded {
		return interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded, Note: applydecomposition.DepthExceededNote}, nil
	}
	return interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded}, nil
}
