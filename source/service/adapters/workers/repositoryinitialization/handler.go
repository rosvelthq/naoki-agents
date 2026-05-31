package repositoryinitialization

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	repoinitprocess "naokiagents/service/core/application/usecases/vcs/repositoryinitialization/process"
	repoinitpayload "naokiagents/service/core/application/usecases/vcs/repositoryinitialization/library/payload"
	"naokiagents/service/core/domain/job"
)

type Handler struct {
	process *repoinitprocess.UseCase
}

func New(process *repoinitprocess.UseCase) *Handler {
	return &Handler{process: process}
}

var _ interfaces.WorkerHandler = (*Handler)(nil)

func (Handler) Kind() job.Kind { return job.KindRepositoryInitialization }

func (h *Handler) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	if _, err := repoinitpayload.DecodePayload(j.Payload); err != nil {
		return interfaces.WorkerReadyResult{Pass: false, Reason: "bad payload: " + err.Error(), BlockKind: interfaces.WorkerBlockCritical}, nil
	}
	return interfaces.WorkerReadyResult{Pass: true}, nil
}

func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	resp, err := h.process.Execute(ctx, repoinitprocess.Command{JobID: j.ID, Payload: j.Payload})
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	return interfaces.WorkerHandlerResult{Status: resp.Status, Note: resp.Note}, nil
}
