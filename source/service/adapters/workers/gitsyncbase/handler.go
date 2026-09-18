package gitsyncbase

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/gitensure"
	gitsyncbaseenqueue "naokiagents/service/core/application/library/jobenqueue/gitsyncbase"
	gitsyncprocess "naokiagents/service/core/application/usecases/tickets/capabilities/gitsync/process"
	publishticket "naokiagents/service/core/application/usecases/tickets/capabilities/publishticket"
	"naokiagents/service/core/domain/job"
)

type Handler struct {
	sync    *gitsyncprocess.UseCase
	publish *publishticket.UseCase // optional; required for publish_after
}

func New(sync *gitsyncprocess.UseCase) *Handler {
	return &Handler{sync: sync}
}

// WithPublishAfter wires Publish so publish_after payloads complete the merge.
func (h *Handler) WithPublishAfter(publish *publishticket.UseCase) *Handler {
	h.publish = publish
	return h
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
		JobID:          j.ID,
	})
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
	note := fmt.Sprintf("code=%s closed=%v", resp.Code, resp.Closed)
	if len(resp.ConflictPaths) > 0 {
		note += " conflicts=" + fmt.Sprint(resp.ConflictPaths)
	}

	if !p.PublishAfter {
		return interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded, Note: note}, nil
	}
	if resp.Code == gitensure.CodeMergeConflict {
		note += " publish_after=skipped(merge_conflict)"
		return interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded, Note: note}, nil
	}
	if resp.Code != gitensure.CodeOK && resp.Code != gitensure.CodeBranchUpdated {
		note += " publish_after=skipped(code=" + string(resp.Code) + ")"
		return interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded, Note: note}, nil
	}
	if h.publish == nil {
		return interfaces.WorkerHandlerResult{
			Status: job.LogStatusUnworkable,
			Note:   note + " publish_after set but publish use case not wired",
		}, nil
	}
	pubResp, perr := h.publish.Execute(ctx, publishticket.Command{
		TicketID:     p.TicketID,
		SkipAutoSync: true,
	})
	if perr != nil {
		return interfaces.WorkerHandlerResult{}, fmt.Errorf("publish_after: %w", perr)
	}
	note += fmt.Sprintf(" published merged=%v done=%v", pubResp.MergedPRs, pubResp.MovedToDone)
	return interfaces.WorkerHandlerResult{Status: job.LogStatusSucceeded, Note: note}, nil
}
