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
	evaluating = false
	h.recordOutcome(ctx, p.RepositoryID, j.ID, resp, err)
	if err != nil {
		return interfaces.WorkerHandlerResult{}, err
	}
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

// recordOutcome writes the workspace status the evaluation ended in and
// announces it. It runs even when the job's context was cancelled: a cancelled
// run used to fail these writes too, leaving the workspace EVALUATING forever
// with nothing to show or retry.
func (h *Handler) recordOutcome(ctx context.Context, repoID, jobID string, resp naokifileeval.Response, err error) {
	ctx = context.WithoutCancel(ctx)
	if err != nil {
		_ = h.naokifiles.SetWorkspaceStatus(ctx, repoID, naokifile.WorkspaceStatusFailed, err.Error(), false)
		h.publishJobFinished(ctx, repoID, jobID, string(job.LogStatusFailed))
		return
	}
	if resp.Status == job.LogStatusSucceeded {
		_ = h.naokifiles.SetWorkspaceStatus(ctx, repoID, naokifile.WorkspaceStatusRunnable, "", true)
	} else {
		_ = h.naokifiles.SetWorkspaceStatus(ctx, repoID, naokifile.WorkspaceStatusFailed, resp.Note, false)
	}
	h.publishJobFinished(ctx, repoID, jobID, string(resp.Status))
}
