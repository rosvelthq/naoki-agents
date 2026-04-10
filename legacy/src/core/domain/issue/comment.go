package issue

import "time"

// Comment represents a single comment on an internal issue.
// The Body field is markdown and may contain <naoki-meta> XML blocks for
// structured, machine-readable metadata.
type Comment struct {
	ID        string
	IssueID   string
	ParentID  string // empty = top-level; non-empty = reply to another comment
	Author    string
	Role      CommentRole
	Kind      CommentKind
	Body      string
	CreatedAt time.Time
	UpdatedAt time.Time
}
