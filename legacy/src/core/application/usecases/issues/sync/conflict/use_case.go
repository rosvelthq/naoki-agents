package conflict

import (
	"context"
	"fmt"
	"time"

	"naokiagents/core/domain/issue"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// Action describes what the sync engine decided after checking for conflicts.
type Action string

const (
	ActionNone           Action = "none"            // no conflict detected
	ActionContentUpdated Action = "content_updated"  // remote content changed, internal updated
	ActionCancelled      Action = "cancelled"        // remote cancelled, internal marked cancelled
)

// Result describes the outcome of a conflict check.
type Result struct {
	Action Action
	Issue  issue.Issue
}

// Command carries the inputs for a conflict check.
type Command struct {
	IssueID string
	Tracker output.IssueTracker
}

// DetectConflict checks whether the remote tracker has changed an issue that
// is currently being worked by the agent (status = in_progress). It implements
// the "remote wins on content, internal wins on status" rule, except when
// the remote cancels — that aborts the pipeline.
type DetectConflict struct {
	repo   output.InternalIssueRepository
	logger output.Logger
}

func NewDetectConflict(repo output.InternalIssueRepository, logger output.Logger) *DetectConflict {
	return &DetectConflict{repo: repo, logger: logger}
}

func (uc *DetectConflict) Execute(ctx context.Context, cmd Command) (Result, error) {
	if cmd.IssueID == "" {
		return Result{}, fmt.Errorf("issue_id is required")
	}
	if cmd.Tracker == nil {
		return Result{}, fmt.Errorf("tracker is required")
	}

	iss, err := uc.repo.Get(ctx, cmd.IssueID)
	if err != nil {
		return Result{}, fmt.Errorf("get issue: %w", err)
	}

	// Only check conflicts for issues being actively worked.
	if iss.Status != issue.StatusInProgress {
		return Result{Action: ActionNone, Issue: iss}, nil
	}

	// Only relevant for synced issues with an external source.
	if iss.ExternalID == "" || iss.Source == "" {
		return Result{Action: ActionNone, Issue: iss}, nil
	}

	// Check if the remote has changed since last sync.
	since := iss.CreatedAt
	if iss.SyncedAt != nil {
		since = *iss.SyncedAt
	}

	changed, err := cmd.Tracker.HasChanged(ctx, iss.ExternalID, since)
	if err != nil {
		return Result{}, fmt.Errorf("check remote changes: %w", err)
	}

	if !changed {
		return Result{Action: ActionNone, Issue: iss}, nil
	}

	// Remote has changed — fetch the latest state.
	remote, err := cmd.Tracker.GetIssue(ctx, iss.ExternalID)
	if err != nil {
		return Result{}, fmt.Errorf("get remote issue: %w", err)
	}

	now := time.Now().UTC()

	// If remote was cancelled, abort: mark internal as cancelled.
	if remote.Status == issue.StatusCancelled {
		iss.Status = issue.StatusCancelled
		iss.SyncedAt = &now
		iss.UpdatedAt = now

		if err := uc.repo.Update(ctx, iss); err != nil {
			return Result{}, fmt.Errorf("cancel issue: %w", err)
		}

		uc.logger.Warn("conflict: remote cancelled in-progress issue",
			ports.F("issue_id", iss.ID),
			ports.F("external_id", iss.ExternalID),
		)
		return Result{Action: ActionCancelled, Issue: iss}, nil
	}

	// Otherwise, remote wins on content — update title, description, etc.
	// but keep internal status (agent is working).
	iss.Title = remote.Title
	iss.Description = remote.Description
	iss.Priority = remote.Priority
	iss.DueDate = remote.DueDate
	iss.Assignee = remote.Assignee
	iss.Labels = remote.Labels
	iss.ExternalUpdatedAt = remote.ExternalUpdatedAt
	iss.SyncedAt = &now
	iss.UpdatedAt = now

	if err := uc.repo.Update(ctx, iss); err != nil {
		return Result{}, fmt.Errorf("update issue content: %w", err)
	}

	uc.logger.Info("conflict: remote content updated during execution",
		ports.F("issue_id", iss.ID),
		ports.F("external_id", iss.ExternalID),
	)
	return Result{Action: ActionContentUpdated, Issue: iss}, nil
}
