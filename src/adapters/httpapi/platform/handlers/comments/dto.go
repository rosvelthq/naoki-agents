package comments

import (
	"time"

	"naokiagents/core/domain/issue"
)

// ---------------------------------------------------------------------------
// Requests
// ---------------------------------------------------------------------------

type AddCommentRequest struct {
	ParentID string `json:"parent_id,omitempty"`
	Author   string `json:"author"`
	Role     string `json:"role"`
	Kind     string `json:"kind"`
	Body     string `json:"body"`
}

type ListCommentsRequest struct {
	Kind   string `json:"kind,omitempty"`
	Role   string `json:"role,omitempty"`
	Since  string `json:"since,omitempty"`
	Cursor string `json:"cursor,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

// ---------------------------------------------------------------------------
// Responses
// ---------------------------------------------------------------------------

type CommentResponse struct {
	ID        string `json:"id"`
	IssueID   string `json:"issue_id"`
	ParentID  string `json:"parent_id,omitempty"`
	Author    string `json:"author"`
	Role      string `json:"role"`
	Kind      string `json:"kind"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type ListCommentsResponse struct {
	Comments   []CommentResponse `json:"comments"`
	NextCursor string            `json:"next_cursor,omitempty"`
}

func toCommentResponse(c issue.Comment) CommentResponse {
	return CommentResponse{
		ID:        c.ID,
		IssueID:   c.IssueID,
		ParentID:  c.ParentID,
		Author:    c.Author,
		Role:      string(c.Role),
		Kind:      string(c.Kind),
		Body:      c.Body,
		CreatedAt: c.CreatedAt.Format(time.RFC3339),
		UpdatedAt: c.UpdatedAt.Format(time.RFC3339),
	}
}
