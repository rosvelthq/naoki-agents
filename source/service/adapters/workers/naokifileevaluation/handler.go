package naokifileevaluation

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	naokifileevalprocess "naokiagents/service/core/application/usecases/workspace/naokifileevaluation/process"
	"naokiagents/service/core/domain/job"
)

type Handler struct {
	process *naokifileevalprocess.UseCase
}

func New(process *naokifileevalprocess.UseCase) *Handler {
	return &Handler{process: process}
}

var _ interfaces.WorkerHandler = (*Handler)(nil)

func (Handler) Kind() job.Kind { return job.KindNaokifileEvaluation }

func (h *Handler) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	return interfaces.WorkerReadyResult{Pass: true}, nil
}

func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	resp, err := h.process.Execute(ctx, naokifileevalprocess.Command{JobID: j.ID, Attempt: j.Attempt, Payload: j.Payload})
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	return interfaces.WorkerHandlerResult{Status: resp.Status, Note: resp.Note}, nil
}
