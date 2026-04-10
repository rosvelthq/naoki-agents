package createissue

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

type CreateIssue struct {
	repo       output.InternalIssueRepository
	logger     output.Logger
	eventStore output.IssueEventStore // optional
}

func NewCreateIssue(repo output.InternalIssueRepository, logger output.Logger) *CreateIssue {
	return &CreateIssue{repo: repo, logger: logger}
}

func (uc *CreateIssue) SetEventStore(es output.IssueEventStore) { uc.eventStore = es }

func (uc *CreateIssue) Execute(ctx context.Context, cmd Command) (issue.Issue, error) {
	if cmd.Title == "" {
		return issue.Issue{}, fmt.Errorf("title is required")
	}
	if cmd.ProjectID == "" {
		return issue.Issue{}, fmt.Errorf("project_id is required")
	}

	id, err := generateID()
	if err != nil {
		return issue.Issue{}, err
	}

	now := time.Now().UTC()

	priority := issue.PriorityMedium
	if cmd.Priority != "" {
		priority = issue.ParsePriority(cmd.Priority)
	}

	source := "manual"
	if cmd.Source != "" {
		source = cmd.Source
	}

	iss := issue.Issue{
		ID:          id,
		ProjectID:   cmd.ProjectID,
		Title:       cmd.Title,
		Description: cmd.Description,
		Status:      issue.StatusBacklog,
		Priority:    priority,
		Labels:      cmd.Labels,
		Assignee:    cmd.Assignee,
		Source:      source,
		ExternalID:  cmd.ExternalID,
		SourceURL:   cmd.ExternalURL,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	if cmd.DueDate != "" {
		t, err := time.Parse(time.RFC3339, cmd.DueDate)
		if err != nil {
			return issue.Issue{}, fmt.Errorf("invalid due_date: %w", err)
		}
		iss.DueDate = &t
	}

	if err := uc.repo.Create(ctx, iss); err != nil {
		return issue.Issue{}, fmt.Errorf("persist issue: %w", err)
	}

	uc.logger.Info("issue created",
		ports.F("issue_id", id),
		ports.F("project_id", cmd.ProjectID),
		ports.F("title", cmd.Title),
	)

	if uc.eventStore != nil {
		evtID, _ := generateID()
		payload, _ := json.Marshal(map[string]string{"title": iss.Title})
		_ = uc.eventStore.Store(ctx, output.IssueEvent{
			ID:        evtID,
			IssueID:   iss.ID,
			ProjectID: iss.ProjectID,
			EventType: "created",
			Payload:   string(payload),
			CreatedAt: now,
		})
	}

	return iss, nil
}

func generateID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate issue ID: %w", err)
	}
	return fmt.Sprintf("%x", b), nil
}
