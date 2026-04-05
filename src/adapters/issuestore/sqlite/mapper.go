package sqlite

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"naokiagents/core/domain/issue"
)

type issueRow struct {
	ID                string
	IssTrackerID      string
	ExternalID        string
	Title             string
	Description       string
	Status            string
	Priority          int
	Assignee          string
	DueDate           sql.NullString
	Labels            string // JSON array
	Comments          string // JSON array
	ExternalUpdatedAt sql.NullString
	SyncedAt          sql.NullString
	CreatedAt         string
	UpdatedAt         string
}

type commentJSON struct {
	Author    string `json:"author"`
	Body      string `json:"body"`
	CreatedAt string `json:"created_at"`
}

func toIssue(r issueRow) (*issue.Issue, error) {
	labels, err := unmarshalStrings(r.Labels)
	if err != nil {
		return nil, fmt.Errorf("unmarshal labels: %w", err)
	}
	comments, err := unmarshalComments(r.Comments)
	if err != nil {
		return nil, fmt.Errorf("unmarshal comments: %w", err)
	}

	iss := &issue.Issue{
		ID:           r.ID,
		IssTrackerID: r.IssTrackerID,
		ExternalID:   r.ExternalID,
		Title:        r.Title,
		Description:  r.Description,
		Status:       issue.Status(r.Status),
		Priority:     issue.Priority(r.Priority),
		Assignee:     r.Assignee,
		Labels:       labels,
		Comments:     comments,
	}
	if r.DueDate.Valid {
		t := parseTime(r.DueDate.String)
		iss.DueDate = &t
	}
	if r.ExternalUpdatedAt.Valid {
		t := parseTime(r.ExternalUpdatedAt.String)
		iss.ExternalUpdatedAt = &t
	}
	if r.SyncedAt.Valid {
		t := parseTime(r.SyncedAt.String)
		iss.SyncedAt = &t
	}
	return iss, nil
}

func fromIssue(iss *issue.Issue) (issueRow, error) {
	labels, err := marshalStrings(iss.Labels)
	if err != nil {
		return issueRow{}, fmt.Errorf("marshal labels: %w", err)
	}
	comments, err := marshalComments(iss.Comments)
	if err != nil {
		return issueRow{}, fmt.Errorf("marshal comments: %w", err)
	}

	now := formatTime(time.Now())
	r := issueRow{
		ID:           iss.ID,
		IssTrackerID: iss.IssTrackerID,
		ExternalID:   iss.ExternalID,
		Title:        iss.Title,
		Description:  iss.Description,
		Status:       string(iss.Status),
		Priority:     int(iss.Priority),
		Assignee:     iss.Assignee,
		Labels:       labels,
		Comments:     comments,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if iss.DueDate != nil {
		r.DueDate = sql.NullString{String: formatTime(*iss.DueDate), Valid: true}
	}
	if iss.ExternalUpdatedAt != nil {
		r.ExternalUpdatedAt = sql.NullString{String: formatTime(*iss.ExternalUpdatedAt), Valid: true}
	}
	if iss.SyncedAt != nil {
		r.SyncedAt = sql.NullString{String: formatTime(*iss.SyncedAt), Valid: true}
	}
	return r, nil
}

func marshalStrings(ss []string) (string, error) {
	if ss == nil {
		ss = []string{}
	}
	b, err := json.Marshal(ss)
	if err != nil {
		return "", fmt.Errorf("json marshal string slice: %w", err)
	}
	return string(b), nil
}

func unmarshalStrings(s string) ([]string, error) {
	var out []string
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return nil, fmt.Errorf("json unmarshal string slice: %w", err)
	}
	return out, nil
}

func marshalComments(comments []issue.Comment) (string, error) {
	if comments == nil {
		comments = []issue.Comment{}
	}
	jsonComments := make([]commentJSON, len(comments))
	for i, c := range comments {
		jsonComments[i] = commentJSON{
			Author:    c.Author,
			Body:      c.Body,
			CreatedAt: formatTime(c.CreatedAt),
		}
	}
	b, err := json.Marshal(jsonComments)
	if err != nil {
		return "", fmt.Errorf("json marshal comments: %w", err)
	}
	return string(b), nil
}

func unmarshalComments(s string) ([]issue.Comment, error) {
	var jsonComments []commentJSON
	if err := json.Unmarshal([]byte(s), &jsonComments); err != nil {
		return nil, fmt.Errorf("json unmarshal comments: %w", err)
	}
	comments := make([]issue.Comment, len(jsonComments))
	for i, c := range jsonComments {
		comments[i] = issue.Comment{
			Author:    c.Author,
			Body:      c.Body,
			CreatedAt: parseTime(c.CreatedAt),
		}
	}
	return comments, nil
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, s)
	return t
}
