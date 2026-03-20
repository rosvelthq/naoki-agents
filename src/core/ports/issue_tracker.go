package ports

import (
	"context"
	"time"

	"naokiagents/core/domain/issue"
)

type IssueTracker interface {
	FetchAssignedIssues(ctx context.Context, agentID string) ([]issue.Issue, error)
	GetIssue(ctx context.Context, externalID string) (issue.Issue, error)
	UpdateStatus(ctx context.Context, externalID string, status issue.Status) error
	AddComment(ctx context.Context, externalID string, comment string) error
	HasChanged(ctx context.Context, externalID string, since time.Time) (bool, error)
}
