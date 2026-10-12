package naokifileevaluation

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	evalpayload "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/evaluation/library/payload"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

// ReleaseInterrupted clears an in-flight EVALUATING workspace when a
// NAOKIFILE_EVALUATION job is abandoned (panic, stale reclaim, etc.).
// Retries leave the row UNCONFIGURED; exhausted attempts mark FAILED.
func ReleaseInterrupted(
	ctx context.Context,
	naokifiles output.NaokifileRepository,
	links output.VCSRepositoryLinkRepository,
	broadcast interfaces.BroadcastService,
	j job.Job,
	reason string,
) {
	if naokifiles == nil || j.Kind != job.KindNaokifileEvaluation {
		return
	}
	p, err := evalpayload.DecodePayload(j.Payload)
	if err != nil {
		return
	}
	status, errMsg := interruptedWorkspaceStatus(j, reason)
	ctx = context.WithoutCancel(ctx)
	_ = naokifiles.SetWorkspaceStatus(ctx, p.RepositoryID, status, errMsg, false)
	if links == nil || broadcast == nil {
		return
	}
	h := &Handler{links: links, broadcast: broadcast}
	h.publishJobFinished(ctx, p.RepositoryID, j.ID, string(job.LogStatusFailed))
}

func interruptedWorkspaceStatus(j job.Job, reason string) (naokifile.WorkspaceStatus, string) {
	if j.Attempt+1 >= j.MaxAttempts {
		msg := reason
		if msg == "" {
			msg = "job interrupted"
		}
		return naokifile.WorkspaceStatusFailed, msg
	}
	return naokifile.WorkspaceStatusUnconfigured, ""
}
