package output

import (
	"context"
	"time"

	"naokiagents/core/domain/issue"
)

// IssueCommentRepository persists and queries comments on internal issues.
type IssueCommentRepository interface {
	// Create persists a new comment.
	Create(ctx context.Context, comment issue.Comment) error

	// Get returns a single comment by ID.
	Get(ctx context.Context, id string) (issue.Comment, error)

	// ListByIssue returns comments belonging to the given issue, filtered and
	// paginated according to opts. Results are ordered chronologically (ASC).
	ListByIssue(ctx context.Context, issueID string, opts ListCommentsOptions) ([]issue.Comment, error)

	// ListReplies returns direct replies to the given parent comment.
	ListReplies(ctx context.Context, parentID string, opts ListCommentsOptions) ([]issue.Comment, error)

	// GetUnansweredQuestions returns comments with kind=question that have no
	// child comment with kind=answer. This is the primary query Naoki uses to
	// detect issues blocked on human clarification.
	GetUnansweredQuestions(ctx context.Context, issueID string) ([]issue.Comment, error)
}

// CommentFilter carries optional predicates for listing comments.
type CommentFilter struct {
	Kind  *issue.CommentKind
	Role  *issue.CommentRole
	Since *time.Time
}

// ListCommentsOptions bundles filter, cursor, and limit for comment queries.
type ListCommentsOptions struct {
	Filter CommentFilter
	Cursor string // opaque cursor (comment ID)
	Limit  int    // 0 = default (50)
}
