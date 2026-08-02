package environmentteardown

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	teardownenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/teardown"
	"naokiagents/service/core/domain/job"
)

type Handler struct {
	teardown *teardownenvironment.UseCase
}

func New(teardown *teardownenvironment.UseCase) *Handler {
	return &Handler{teardown: teardown}
}

func (Handler) Kind() job.Kind { return job.KindEnvironmentTeardown }

func (h *Handler) IsHandleable(context.Context, job.Job) (interfaces.WorkerReadyResult, error) {
	return interfaces.WorkerReadyResult{Pass: true}, nil
}

func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	p, err := job.UnmarshalEnvironmentTeardownPayload(j.Payload)
	if err != nil {
		return interfaces.WorkerHandlerResult{
			Status: job.LogStatusUnworkable,
			Note:   "bad payload: " + err.Error(),
		}, nil
	}
	if p.EnvironmentID == "" && p.TicketID == "" {
		return interfaces.WorkerHandlerResult{
			Status: job.LogStatusUnworkable,
			Note:   "missing environment_id and ticket_id",
		}, nil
	}
	if _, err := h.teardown.Execute(ctx, teardownenvironment.Command{
		EnvironmentID: p.EnvironmentID,
		TicketID:      p.TicketID,
		Reboot:        p.Reboot,
		CreatedBy:     p.CreatedBy,
	}); err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	return interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded}, nil
}
