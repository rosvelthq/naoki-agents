// Package decomposition is the driving adapter for DECOMPOSITION jobs.
package decomposition

import (
	"context"
	"fmt"

	"naokiagents/service/adapters/workers"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobresult"
	applydecomposition "naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/apply"
	decomppayload "naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/library/payload"
	processdecomposition "naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/process"
	"naokiagents/service/core/domain/job"
)

// Handler runs process → apply for a single claimed job.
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

func (Handler) Kind() job.Kind { return job.KindDecomposition }

func (h *Handler) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	return interfaces.WorkerReadyResult{Pass: true}, nil
}

func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	payload, err := decomppayload.DecodePayload(j.Payload)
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

	resp, applyErr := h.apply.Execute(ctx, applydecomposition.Command{
		JobID: j.ID, ParentID: result.ParentID, EvaluationRef: payload.EvaluationRef,
		Children: result.Children, Summary: result.Summary, Reasoning: result.Reasoning,
	})
	status, note := workers.FromDecompositionApply(applyErr, resp.FallbackExecution)
	return interfaces.WorkerHandlerResult{
		Status: status,
		Note:   note,
		Result: jobresult.WithEventID(resp.DecompositionID),
	}, nil
}
