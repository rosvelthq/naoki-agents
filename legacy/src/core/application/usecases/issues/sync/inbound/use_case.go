package inboundsync

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"time"

	"naokiagents/core/domain/issue"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// Result summarises what happened during an inbound sync cycle.
type Result struct {
	Created int
	Updated int
	Skipped int
}

// InboundSync fetches issues from a remote tracker and upserts them into the
// internal issue repository. Matching is by (project_id, source, external_id).
type InboundSync struct {
	repo       output.InternalIssueRepository
	logger     output.Logger
	eventStore output.IssueEventStore // optional
}

func NewInboundSync(repo output.InternalIssueRepository, logger output.Logger) *InboundSync {
	return &InboundSync{repo: repo, logger: logger}
}

func (uc *InboundSync) SetEventStore(es output.IssueEventStore) { uc.eventStore = es }

func (uc *InboundSync) Execute(ctx context.Context, cmd Command) (Result, error) {
	if cmd.ProjectID == "" {
		return Result{}, fmt.Errorf("project_id is required")
	}
	if cmd.Tracker == nil {
		return Result{}, fmt.Errorf("tracker is required")
	}

	remoteIssues, err := cmd.Tracker.FetchAssignedIssues(ctx, cmd.AgentID)
	if err != nil {
		return Result{}, fmt.Errorf("fetch assigned issues: %w", err)
	}

	uc.logger.Info("inbound sync: fetched remote issues",
		ports.F("project_id", cmd.ProjectID),
		ports.F("source", cmd.Source),
		ports.F("count", len(remoteIssues)),
	)

	var res Result
	for _, remote := range remoteIssues {
		if remote.ExternalID == "" {
			uc.logger.Warn("inbound sync: skipping issue without external ID",
				ports.F("title", remote.Title),
			)
			res.Skipped++
			continue
		}

		created, err := uc.upsert(ctx, cmd.ProjectID, cmd.Source, remote)
		if err != nil {
			uc.logger.Error("inbound sync: upsert failed",
				ports.F("external_id", remote.ExternalID),
				ports.F("error", err.Error()),
			)
			continue
		}

		if created {
			res.Created++
		} else {
			res.Updated++
		}
	}

	uc.logger.Info("inbound sync: complete",
		ports.F("project_id", cmd.ProjectID),
		ports.F("created", res.Created),
		ports.F("updated", res.Updated),
		ports.F("skipped", res.Skipped),
	)

	return res, nil
}

// upsert creates or updates an internal issue from a remote issue.
// Returns true if a new issue was created, false if an existing one was updated.
func (uc *InboundSync) upsert(ctx context.Context, projectID, source string, remote issue.Issue) (bool, error) {
	now := time.Now().UTC()

	existing, err := uc.repo.GetByExternalID(ctx, projectID, source, remote.ExternalID)
	if err != nil {
		// Not found — create.
		id, idErr := generateID()
		if idErr != nil {
			return false, idErr
		}

		iss := issue.Issue{
			ID:                id,
			ProjectID:         projectID,
			ExternalID:        remote.ExternalID,
			Title:             remote.Title,
			Description:       remote.Description,
			Status:            mapRemoteStatus(remote.Status),
			Priority:          remote.Priority,
			DueDate:           remote.DueDate,
			Assignee:          remote.Assignee,
			Labels:            remote.Labels,
			Source:             source,
			SourceURL:         remote.SourceURL,
			ExternalUpdatedAt: remote.ExternalUpdatedAt,
			SyncedAt:          &now,
			CreatedAt:         now,
			UpdatedAt:         now,
		}

		if err := uc.repo.Create(ctx, iss); err != nil {
			return false, fmt.Errorf("create internal issue: %w", err)
		}

		uc.logger.Info("inbound sync: created issue",
			ports.F("issue_id", id),
			ports.F("external_id", remote.ExternalID),
		)

		if uc.eventStore != nil {
			evtID, _ := generateID()
			payload, _ := json.Marshal(map[string]string{
				"source":      source,
				"external_id": remote.ExternalID,
			})
			_ = uc.eventStore.Store(ctx, output.IssueEvent{
				ID:        "evt-" + evtID,
				IssueID:   id,
				ProjectID: projectID,
				EventType: "synced",
				Payload:   string(payload),
				CreatedAt: now,
			})
		}

		return true, nil
	}

	// Existing issue found — update if remote has changed since last sync.
	if existing.SyncedAt != nil && remote.ExternalUpdatedAt != nil {
		if !remote.ExternalUpdatedAt.After(*existing.SyncedAt) {
			// No changes since last sync — skip.
			return false, nil
		}
	}

	// Remote wins on content fields.
	existing.Title = remote.Title
	existing.Description = remote.Description
	existing.Priority = remote.Priority
	existing.DueDate = remote.DueDate
	existing.Assignee = remote.Assignee
	existing.Labels = remote.Labels
	existing.SourceURL = remote.SourceURL
	existing.ExternalUpdatedAt = remote.ExternalUpdatedAt
	existing.SyncedAt = &now
	existing.UpdatedAt = now

	// Remote wins on status only if the internal issue is NOT actively being
	// worked (in_progress). If the remote cancels, that's handled separately
	// via conflict detection.
	if !existing.Status.IsFinal() && existing.Status != issue.StatusInProgress {
		existing.Status = mapRemoteStatus(remote.Status)
	}

	if err := uc.repo.Update(ctx, existing); err != nil {
		return false, fmt.Errorf("update internal issue: %w", err)
	}

	uc.logger.Info("inbound sync: updated issue",
		ports.F("issue_id", existing.ID),
		ports.F("external_id", remote.ExternalID),
	)
	return false, nil
}

// mapRemoteStatus maps a remote tracker status to an internal status.
// Remote statuses already use the same Status type via the tracker adapter's
// value mappings, so this is mostly a pass-through with a safe default.
func mapRemoteStatus(s issue.Status) issue.Status {
	switch s {
	case issue.StatusBacklog, issue.StatusTodo, issue.StatusInProgress, issue.StatusDone, issue.StatusCancelled:
		return s
	default:
		return issue.StatusBacklog
	}
}

func generateID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate issue ID: %w", err)
	}
	return fmt.Sprintf("%x", b), nil
}
