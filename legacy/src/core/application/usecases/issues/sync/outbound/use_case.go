package outboundsync

import (
	"context"
	"fmt"
	"time"

	"naokiagents/core/domain/issue"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// Result summarises what happened during an outbound sync cycle.
type Result struct {
	StatusPushed int
	Skipped      int
	Errors       int
}

// OutboundSync pushes internal status changes back to the remote tracker.
// It looks for internal issues whose status has changed since the last sync
// (updated_at > synced_at) and that originated from the given source.
type OutboundSync struct {
	repo   output.InternalIssueRepository
	logger output.Logger
}

func NewOutboundSync(repo output.InternalIssueRepository, logger output.Logger) *OutboundSync {
	return &OutboundSync{repo: repo, logger: logger}
}

func (uc *OutboundSync) Execute(ctx context.Context, cmd Command) (Result, error) {
	if cmd.ProjectID == "" {
		return Result{}, fmt.Errorf("project_id is required")
	}
	if cmd.Tracker == nil {
		return Result{}, fmt.Errorf("tracker is required")
	}

	// List all non-manual issues from this source that need outbound sync.
	// We look for issues where updated_at > synced_at, which indicates a
	// local change that hasn't been pushed yet.
	issues, err := uc.repo.ListByProject(ctx, cmd.ProjectID, output.ListIssuesOptions{
		Limit: 0, // all
	})
	if err != nil {
		return Result{}, fmt.Errorf("list issues: %w", err)
	}

	var res Result
	now := time.Now().UTC()

	for _, iss := range issues {
		if iss.Source != cmd.Source || iss.ExternalID == "" {
			continue
		}

		if !needsOutboundSync(iss) {
			res.Skipped++
			continue
		}

		if err := cmd.Tracker.UpdateStatus(ctx, iss.ExternalID, iss.Status); err != nil {
			uc.logger.Error("outbound sync: push status failed",
				ports.F("issue_id", iss.ID),
				ports.F("external_id", iss.ExternalID),
				ports.F("status", string(iss.Status)),
				ports.F("error", err.Error()),
			)
			res.Errors++
			continue
		}

		// Stamp synced_at to mark the push as done.
		iss.SyncedAt = &now
		if err := uc.repo.Update(ctx, iss); err != nil {
			uc.logger.Error("outbound sync: update synced_at failed",
				ports.F("issue_id", iss.ID),
				ports.F("error", err.Error()),
			)
			res.Errors++
			continue
		}

		uc.logger.Info("outbound sync: pushed status",
			ports.F("issue_id", iss.ID),
			ports.F("external_id", iss.ExternalID),
			ports.F("status", string(iss.Status)),
		)
		res.StatusPushed++
	}

	uc.logger.Info("outbound sync: complete",
		ports.F("project_id", cmd.ProjectID),
		ports.F("pushed", res.StatusPushed),
		ports.F("skipped", res.Skipped),
		ports.F("errors", res.Errors),
	)

	return res, nil
}

// needsOutboundSync returns true if the issue has local changes that should
// be pushed to the remote tracker. This is detected by updated_at being
// after synced_at.
func needsOutboundSync(iss issue.Issue) bool {
	if iss.SyncedAt == nil {
		// Never synced — but has an external ID, so it was imported.
		// Push any status changes.
		return true
	}
	return iss.UpdatedAt.After(*iss.SyncedAt)
}
