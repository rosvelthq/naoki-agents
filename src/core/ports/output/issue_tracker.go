package output

import (
	"context"
	"encoding/json"
	"time"

	"naokiagents/core/domain/issue"
)

type IssueTracker interface {
	GetSchema(ctx context.Context, dashboardID string) (json.RawMessage, error)
	FetchAssignedIssues(ctx context.Context, agentID string) ([]issue.Issue, error)
	GetIssue(ctx context.Context, externalID string) (issue.Issue, error)
	UpdateStatus(ctx context.Context, externalID string, status issue.Status) error
	AddComment(ctx context.Context, externalID string, comment string) error

	GetLabels(ctx context.Context, externalID string) ([]string, error)
	SetLabels(ctx context.Context, externalID string, labels []string) error
	AddLabel(ctx context.Context, externalID string, label string) error
	RemoveLabel(ctx context.Context, externalID string, label string) error

	HasChanged(ctx context.Context, externalID string, since time.Time) (bool, error)
	CheckRelevance(ctx context.Context, externalID string, since time.Time) (issue.ChangeRelevance, error)

	GetClarificationState(ctx context.Context, externalID string) (issue.ClarificationState, error)
	RequestClarification(ctx context.Context, externalID string, questions []string) error
}
