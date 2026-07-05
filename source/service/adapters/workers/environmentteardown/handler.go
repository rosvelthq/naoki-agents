package environmentteardown

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	destroyenvironment "naokiagents/service/core/application/usecases/orchestrator/resources/environments/destroy"
	listenvironments "naokiagents/service/core/application/usecases/orchestrator/resources/environments/list"
	"naokiagents/service/core/domain/job"
)

type Handler struct {
	list    *listenvironments.UseCase
	destroy *destroyenvironment.UseCase
}

func New(list *listenvironments.UseCase, destroy *destroyenvironment.UseCase) *Handler {
	return &Handler{list: list, destroy: destroy}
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
	if p.TicketID == "" {
		return interfaces.WorkerHandlerResult{
			Status: job.LogStatusUnworkable,
			Note:   "missing ticket_id",
		}, nil
	}
	resp, err := h.list.Execute(ctx, listenvironments.Command{TicketID: p.TicketID, Limit: 10})
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	for _, item := range resp.Items {
		if _, err := h.destroy.Execute(ctx, destroyenvironment.Command{EnvironmentID: item.ID}); err != nil {
			return interfaces.WorkerHandlerResult{}, err
		}
	}
	return interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded}, nil
}
