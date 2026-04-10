package output

import (
	"context"
	"time"

	"naokiagents/core/domain/issue"
)

// InternalIssueRepository persists issues that belong to the built-in
// per-project tracker (no external sync dependency).
type InternalIssueRepository interface {
	Create(ctx context.Context, iss issue.Issue) error
	Get(ctx context.Context, id string) (issue.Issue, error)
	Update(ctx context.Context, iss issue.Issue) error
	Delete(ctx context.Context, id string) error
	ListByProject(ctx context.Context, projectID string, opts ListIssuesOptions) ([]issue.Issue, error)
	GetByExternalID(ctx context.Context, projectID, source, externalID string) (issue.Issue, error)
	CountByStatus(ctx context.Context, projectID string) (map[issue.Status]int, error)
}

// IssueFilter constrains which issues are returned by list queries.
type IssueFilter struct {
	Status   *issue.Status
	Priority *issue.Priority
	Assignee *string
	Label    *string
	Search   *string // LIKE search across title and description
	DueFrom  *time.Time
	DueTo    *time.Time
}

// IssueSortField defines the column used for ordering list results.
type IssueSortField string

const (
	SortByCreatedAt IssueSortField = "created_at"
	SortByUpdatedAt IssueSortField = "updated_at"
	SortByDueDate   IssueSortField = "due_date"
	SortByPriority  IssueSortField = "priority"
)

// ListIssuesOptions combines filtering, sorting, and cursor pagination.
type ListIssuesOptions struct {
	Filter IssueFilter
	Sort   IssueSortField // defaults to created_at DESC
	Cursor string         // opaque cursor (issue ID); results start after this ID
	Limit  int            // 0 means no limit
}
