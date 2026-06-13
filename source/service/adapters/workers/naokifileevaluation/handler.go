package naokifileevaluation

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	naokifileeval "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/evaluation"
	"naokiagents/service/core/domain/job"
)

type Handler struct {
	eval *naokifileeval.UseCase
}

func New(eval *naokifileeval.UseCase) *Handler {
	return &Handler{eval: eval}
}

var _ interfaces.WorkerHandler = (*Handler)(nil)

func (Handler) Kind() job.Kind { return job.KindNaokifileEvaluation }

func (h *Handler) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	return interfaces.WorkerReadyResult{Pass: true}, nil
}

func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	resp, err := h.eval.Execute(ctx, naokifileeval.Command{JobID: j.ID, Attempt: j.Attempt, Payload: j.Payload})
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	return interfaces.WorkerHandlerResult{Status: resp.Status, Note: resp.Note}, nil
}
