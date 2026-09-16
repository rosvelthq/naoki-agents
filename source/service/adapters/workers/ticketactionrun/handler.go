package ticketactionrun

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	ticketactionrunenqueue "naokiagents/service/core/application/library/jobenqueue/ticketactionrun"
	processticketactions "naokiagents/service/core/application/usecases/tickets/capabilities/ticketactions/process"
	"naokiagents/service/core/domain/job"
)

type Handler struct {
	process *processticketactions.UseCase
}

func New(process *processticketactions.UseCase) *Handler {
	return &Handler{process: process}
}

func (Handler) Kind() job.Kind { return job.KindTicketActionRun }

func (h *Handler) IsHandleable(context.Context, job.Job) (interfaces.WorkerReadyResult, error) {
	return interfaces.WorkerReadyResult{Pass: true}, nil
}

func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	p, err := ticketactionrunenqueue.Unmarshal(j.Payload)
	if err != nil {
		return interfaces.WorkerHandlerResult{
			Status: job.LogStatusUnworkable,
			Note:   "bad payload: " + err.Error(),
		}, nil
	}
	if p.RunID == "" {
		return interfaces.WorkerHandlerResult{
			Status: job.LogStatusUnworkable,
			Note:   "missing run_id",
		}, nil
	}
	resp, err := h.process.Execute(ctx, processticketactions.Command{
		RunID:          p.RunID,
		OrganizationID: j.OrganizationID,
	})
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	return interfaces.WorkerHandlerResult{
		Status: job.LogStatusSucceeded,
		Note:   fmt.Sprintf("status=%s", resp.Status),
	}, nil
}
