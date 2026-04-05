package output

import (
	"context"

	"naokiagents/core/domain/issue"
)

type IssueStore interface {
	Upsert(ctx context.Context, iss *issue.Issue) error
	GetByID(ctx context.Context, id string) (*issue.Issue, error)
	GetByExternalID(ctx context.Context, issTrackerID, externalID string) (*issue.Issue, error)
	ListByTracker(ctx context.Context, issTrackerID string) ([]*issue.Issue, error)
	ListByStatus(ctx context.Context, issTrackerID string, status issue.Status) ([]*issue.Issue, error)
	Delete(ctx context.Context, id string) error
}
