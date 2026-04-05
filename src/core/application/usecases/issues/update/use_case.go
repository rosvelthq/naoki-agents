package updateissue

import (
	"context"
	"fmt"
	"time"

	"naokiagents/core/domain/issue"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

type UpdateIssue struct {
	repo   output.InternalIssueRepository
	logger output.Logger
}

func NewUpdateIssue(repo output.InternalIssueRepository, logger output.Logger) *UpdateIssue {
	return &UpdateIssue{repo: repo, logger: logger}
}

func (uc *UpdateIssue) Execute(ctx context.Context, cmd Command) (issue.Issue, error) {
	if cmd.IssueID == "" {
		return issue.Issue{}, fmt.Errorf("issue_id is required")
	}

	iss, err := uc.repo.Get(ctx, cmd.IssueID)
	if err != nil {
		return issue.Issue{}, fmt.Errorf("get issue: %w", err)
	}

	if cmd.Title != nil {
		if *cmd.Title == "" {
			return issue.Issue{}, fmt.Errorf("title cannot be empty")
		}
		iss.Title = *cmd.Title
	}
	if cmd.Description != nil {
		iss.Description = *cmd.Description
	}
	if cmd.Priority != nil {
		iss.Priority = issue.ParsePriority(*cmd.Priority)
	}
	if cmd.Labels != nil {
		iss.Labels = cmd.Labels
	}
	if cmd.Assignee != nil {
		iss.Assignee = *cmd.Assignee
	}
	if cmd.DueDate != nil {
		if *cmd.DueDate == "" {
			iss.DueDate = nil
		} else {
			t, err := time.Parse(time.RFC3339, *cmd.DueDate)
			if err != nil {
				return issue.Issue{}, fmt.Errorf("invalid due_date: %w", err)
			}
			iss.DueDate = &t
		}
	}

	iss.UpdatedAt = time.Now().UTC()

	if err := uc.repo.Update(ctx, iss); err != nil {
		return issue.Issue{}, fmt.Errorf("update issue: %w", err)
	}

	uc.logger.Info("issue updated",
		ports.F("issue_id", cmd.IssueID),
	)

	return iss, nil
}
