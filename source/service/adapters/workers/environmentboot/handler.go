package environmentboot

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	bootenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/boot"
	"naokiagents/service/core/domain/job"
)

type Handler struct {
	boot *bootenvironment.UseCase
}

func New(boot *bootenvironment.UseCase) *Handler {
	return &Handler{boot: boot}
}

func (Handler) Kind() job.Kind { return job.KindEnvironmentBoot }

func (h *Handler) IsHandleable(context.Context, job.Job) (interfaces.WorkerReadyResult, error) {
	return interfaces.WorkerReadyResult{Pass: true}, nil
}

func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	p, err := job.UnmarshalEnvironmentBootPayload(j.Payload)
	if err != nil {
		return interfaces.WorkerHandlerResult{
			Status: job.LogStatusUnworkable,
			Note:   "bad payload: " + err.Error(),
		}, nil
	}
	if p.EnvironmentID == "" {
		return interfaces.WorkerHandlerResult{
			Status: job.LogStatusUnworkable,
			Note:   "missing environment_id",
		}, nil
	}
	if _, err := h.boot.Execute(ctx, bootenvironment.Command{EnvironmentID: p.EnvironmentID}); err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	return interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded}, nil
}
