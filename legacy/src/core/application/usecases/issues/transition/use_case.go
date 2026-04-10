package transitionstatus

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"time"

	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/issue/event"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

type TransitionStatus struct {
	repo       output.InternalIssueRepository
	logger     output.Logger
	eventStore output.IssueEventStore // optional
}

func NewTransitionStatus(repo output.InternalIssueRepository, logger output.Logger) *TransitionStatus {
	return &TransitionStatus{repo: repo, logger: logger}
}

func (uc *TransitionStatus) SetEventStore(es output.IssueEventStore) { uc.eventStore = es }

// Result carries the updated issue and the domain event for downstream consumers.
type Result struct {
	Issue issue.Issue
	Event event.IssueStatusChanged
}

func (uc *TransitionStatus) Execute(ctx context.Context, cmd Command) (Result, error) {
	if cmd.IssueID == "" {
		return Result{}, fmt.Errorf("issue_id is required")
	}

	newStatus := issue.Status(cmd.NewStatus)

	iss, err := uc.repo.Get(ctx, cmd.IssueID)
	if err != nil {
		return Result{}, fmt.Errorf("get issue: %w", err)
	}

	oldStatus := iss.Status
	if err := oldStatus.ValidateTransition(newStatus); err != nil {
		return Result{}, err
	}

	iss.Status = newStatus
	iss.UpdatedAt = time.Now().UTC()

	if err := uc.repo.Update(ctx, iss); err != nil {
		return Result{}, fmt.Errorf("update issue: %w", err)
	}

	evt := event.IssueStatusChanged{
		IssueID:    iss.ID,
		ProjectID:  iss.ProjectID,
		OldStatus:  oldStatus,
		NewStatus:  newStatus,
		OccurredAt: iss.UpdatedAt,
	}

	uc.logger.Info("issue status transitioned",
		ports.F("issue_id", iss.ID),
		ports.F("from", string(oldStatus)),
		ports.F("to", string(newStatus)),
	)

	if uc.eventStore != nil {
		evtID := generateEventID()
		payload, _ := json.Marshal(map[string]string{
			"old_status": string(oldStatus),
			"new_status": string(newStatus),
		})
		_ = uc.eventStore.Store(ctx, output.IssueEvent{
			ID:        evtID,
			IssueID:   iss.ID,
			ProjectID: iss.ProjectID,
			EventType: "status_changed",
			Payload:   string(payload),
			CreatedAt: iss.UpdatedAt,
		})
	}

	return Result{Issue: iss, Event: evt}, nil
}

func generateEventID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return fmt.Sprintf("evt-%x", b)
}
