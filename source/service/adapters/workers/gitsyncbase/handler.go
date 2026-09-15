package gitsyncbase

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	gitsyncbaseenqueue "naokiagents/service/core/application/library/jobenqueue/gitsyncbase"
	gitsyncprocess "naokiagents/service/core/application/usecases/tickets/capabilities/gitsync/process"
	"naokiagents/service/core/domain/job"
)

type Handler struct {
	sync *gitsyncprocess.UseCase
}

func New(sync *gitsyncprocess.UseCase) *Handler {
	return &Handler{sync: sync}
}

func (Handler) Kind() job.Kind { return job.KindGitSyncBase }

func (h *Handler) IsHandleable(context.Context, job.Job) (interfaces.WorkerReadyResult, error) {
	return interfaces.WorkerReadyResult{Pass: true}, nil
}

func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	p, err := gitsyncbaseenqueue.Unmarshal(j.Payload)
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
	resp, err := h.sync.Execute(ctx, gitsyncprocess.Command{
		TicketID:       p.TicketID,
		EnvironmentID:  p.EnvironmentID,
		BaseBranch:     p.BaseBranch,
		HeadBranch:     p.HeadBranch,
		OrganizationID: j.OrganizationID,
	})
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	note := fmt.Sprintf("code=%s closed=%v", resp.Code, resp.Closed)
	if len(resp.ConflictPaths) > 0 {
		note += " conflicts=" + fmt.Sprint(resp.ConflictPaths)
	}
	return interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded, Note: note}, nil
}
