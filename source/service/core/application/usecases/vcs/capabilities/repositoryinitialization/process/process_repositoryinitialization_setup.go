package process

import (
	"context"
	"log/slog"

	"naokiagents/service/core/application/interfaces"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

// WithSetups lets the job advance the vcs_link_setups row the person is
// watching. Without it (or on payloads queued before setups existed) the job
// runs exactly as before, silently.
func (u *UseCase) WithSetups(setups output.VCSLinkSetupRepository, broadcast interfaces.BroadcastService) *UseCase {
	u.setups = setups
	u.broadcast = broadcast
	return u
}

// setupTracker reports one job's progress on its setup row. Recording is best
// effort: a failure to write a stage is logged and never fails the job.
type setupTracker struct {
	setups    output.VCSLinkSetupRepository
	broadcast interfaces.BroadcastService
	projectID string
	setupID   string
	linkID    string
}

func (u *UseCase) trackSetup(projectID, setupID string) *setupTracker {
	if u.setups == nil || setupID == "" {
		return &setupTracker{}
	}
	return &setupTracker{setups: u.setups, broadcast: u.broadcast, projectID: projectID, setupID: setupID}
}

func (t *setupTracker) advance(ctx context.Context, stage vcs.LinkSetupStage, errText string) {
	if t.setups == nil {
		return
	}
	// The job may be cancelled while it reports; the person still has to see
	// where it stopped.
	ctx = context.WithoutCancel(ctx)
	if err := t.setups.Advance(ctx, t.setupID, stage, errText, t.linkID); err != nil {
		slog.Warn("link setup stage not recorded", "setup", t.setupID, "stage", stage, "err", err)
		return
	}
	if t.broadcast == nil {
		return
	}
	if err := t.broadcast.Publish(ctx, broadcastutil.ProjectSetupChanged{
		ProjectID: t.projectID,
		SetupID:   t.setupID,
		Stage:     string(stage),
	}); err != nil {
		slog.Warn("link setup broadcast failed", "setup", t.setupID, "err", err)
	}
}

// finish records how the job ended: linked on success, failed with the
// reason otherwise. Repository initialization runs once (no retries), so a
// crash is final too.
func (t *setupTracker) finish(ctx context.Context, resp Response, err error) {
	switch {
	case err != nil:
		t.advance(ctx, vcs.LinkSetupFailed, err.Error())
	case resp.Status == job.LogStatusSucceeded:
		t.advance(ctx, vcs.LinkSetupLinked, "")
	default:
		note := resp.Note
		if note == "" {
			note = string(resp.Status)
		}
		t.advance(ctx, vcs.LinkSetupFailed, note)
	}
}
