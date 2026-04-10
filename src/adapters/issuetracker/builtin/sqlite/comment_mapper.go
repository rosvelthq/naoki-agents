package sqlite

import (
	"database/sql"

	"naokiagents/core/domain/issue"
)

type commentRow struct {
	ID        string
	IssueID   string
	ParentID  sql.NullString
	Author    string
	Role      string
	Kind      string
	Body      string
	CreatedAt string
	UpdatedAt string
}

func toComment(r commentRow) issue.Comment {
	c := issue.Comment{
		ID:        r.ID,
		IssueID:   r.IssueID,
		Author:    r.Author,
		Role:      issue.CommentRole(r.Role),
		Kind:      issue.CommentKind(r.Kind),
		Body:      r.Body,
		CreatedAt: parseTime(r.CreatedAt),
		UpdatedAt: parseTime(r.UpdatedAt),
	}
	if r.ParentID.Valid {
		c.ParentID = r.ParentID.String
	}
	return c
}

func fromComment(c issue.Comment) commentRow {
	r := commentRow{
		ID:        c.ID,
		IssueID:   c.IssueID,
		Author:    c.Author,
		Role:      string(c.Role),
		Kind:      string(c.Kind),
		Body:      c.Body,
		CreatedAt: formatTime(c.CreatedAt),
		UpdatedAt: formatTime(c.UpdatedAt),
	}
	if c.ParentID != "" {
		r.ParentID = sql.NullString{String: c.ParentID, Valid: true}
	}
	return r
}
