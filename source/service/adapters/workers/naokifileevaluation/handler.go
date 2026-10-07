package naokifileevaluation

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	evalpayload "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/evaluation/library/payload"
	naokifileeval "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/evaluation"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

type Handler struct {
	eval        *naokifileeval.UseCase
	naokifiles  output.NaokifileRepository
	links       output.VCSRepositoryLinkRepository
	broadcast   interfaces.BroadcastService
}

func New(
	eval *naokifileeval.UseCase,
	naokifiles output.NaokifileRepository,
	links output.VCSRepositoryLinkRepository,
	broadcast interfaces.BroadcastService,
) *Handler {
	return &Handler{eval: eval, naokifiles: naokifiles, links: links, broadcast: broadcast}
}

var _ interfaces.WorkerHandler = (*Handler)(nil)

func (Handler) Kind() job.Kind { return job.KindNaokifileEvaluation }

func (h *Handler) IsHandleable(ctx context.Context, j job.Job) (interfaces.WorkerReadyResult, error) {
	return interfaces.WorkerReadyResult{Pass: true}, nil
}

func (h *Handler) Handle(ctx context.Context, j job.Job) (interfaces.WorkerHandlerResult, error) {
	p, err := evalpayload.DecodePayload(j.Payload)
	if err != nil {
		return interfaces.WorkerHandlerResult{Status: job.LogStatusFailed, Note: "payload: " + err.Error()}, nil
	}

	evaluating := false
	defer func() {
		if r := recover(); r != nil {
			if evaluating {
				ReleaseInterrupted(ctx, h.naokifiles, h.links, h.broadcast, j, fmt.Sprintf("worker panic: %v", r))
			}
			panic(r)
		}
	}()

	_ = h.naokifiles.SetWorkspaceStatus(ctx, p.RepositoryID, naokifile.WorkspaceStatusEvaluating, "", false)
	evaluating = true
	h.publishJobClaimed(ctx, p.RepositoryID, j.ID)

	resp, err := h.eval.Execute(ctx, naokifileeval.Command{JobID: j.ID, OrganizationID: j.OrganizationID, Attempt: j.Attempt, Payload: j.Payload})
	if err != nil {
		evaluating = false
		_ = h.naokifiles.SetWorkspaceStatus(ctx, p.RepositoryID, naokifile.WorkspaceStatusFailed, err.Error(), false)
		h.publishJobFinished(ctx, p.RepositoryID, j.ID, string(job.LogStatusFailed))
		return interfaces.WorkerHandlerResult{}, err
	}

	evaluating = false
	switch resp.Status {
	case job.LogStatusSucceeded:
		_ = h.naokifiles.SetWorkspaceStatus(ctx, p.RepositoryID, naokifile.WorkspaceStatusRunnable, "", true)
	case job.LogStatusFailed, job.LogStatusUnworkable:
		_ = h.naokifiles.SetWorkspaceStatus(ctx, p.RepositoryID, naokifile.WorkspaceStatusFailed, resp.Note, false)
	default:
		_ = h.naokifiles.SetWorkspaceStatus(ctx, p.RepositoryID, naokifile.WorkspaceStatusFailed, resp.Note, false)
	}
	h.publishJobFinished(ctx, p.RepositoryID, j.ID, string(resp.Status))

	return interfaces.WorkerHandlerResult{Status: resp.Status, Note: resp.Note}, nil
}

func (h *Handler) publishJobClaimed(ctx context.Context, repositoryID, jobID string) {
	if h.broadcast == nil || h.links == nil {
		return
	}
	for _, projectID := range h.projectIDs(ctx, repositoryID) {
		_ = h.broadcast.Publish(ctx, broadcastutil.ProjectJobClaimed{
			ProjectID: projectID,
			JobID:     jobID,
			JobKind:   string(job.KindNaokifileEvaluation),
		})
	}
}

func (h *Handler) publishJobFinished(ctx context.Context, repositoryID, jobID, result string) {
	if h.broadcast == nil || h.links == nil {
		return
	}
	for _, projectID := range h.projectIDs(ctx, repositoryID) {
		_ = h.broadcast.Publish(ctx, broadcastutil.ProjectJobFinished{
			ProjectID: projectID,
			JobID:     jobID,
			JobKind:   string(job.KindNaokifileEvaluation),
			Result:    result,
		})
	}
}

func (h *Handler) projectIDs(ctx context.Context, repositoryID string) []string {
	ids, err := h.links.ListProjectIDsByRepositoryID(ctx, repositoryID)
	if err != nil || len(ids) == 0 {
		if pid, err := h.links.GetProjectIDByRepositoryID(ctx, repositoryID); err == nil && pid != "" {
			return []string{pid}
		}
		return nil
	}
	return ids
}
