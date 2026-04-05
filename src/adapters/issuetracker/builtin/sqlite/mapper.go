package sqlite

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"naokiagents/core/domain/issue"
)

type issueRow struct {
	ID          string
	ProjectID   string
	Title       string
	Description string
	Status      string
	Priority    string
	Labels      string // JSON array
	DueDate     sql.NullString
	Assignee    string
	CreatedAt   string
	UpdatedAt   string
	Source      string
	ExternalID  sql.NullString
	ExternalURL sql.NullString
	SyncedAt    sql.NullString
}

func toIssue(r issueRow) (issue.Issue, error) {
	labels, err := unmarshalStrings(r.Labels)
	if err != nil {
		return issue.Issue{}, fmt.Errorf("unmarshal labels: %w", err)
	}
	iss := issue.Issue{
		ID:          r.ID,
		ProjectID:   r.ProjectID,
		Title:       r.Title,
		Description: r.Description,
		Status:      issue.Status(r.Status),
		Priority:    issue.ParsePriority(r.Priority),
		Assignee:    r.Assignee,
		Labels:      labels,
		Source:      r.Source,
		CreatedAt:   parseTime(r.CreatedAt),
		UpdatedAt:   parseTime(r.UpdatedAt),
	}
	if r.DueDate.Valid {
		t := parseTime(r.DueDate.String)
		iss.DueDate = &t
	}
	if r.ExternalID.Valid {
		iss.ExternalID = r.ExternalID.String
	}
	if r.ExternalURL.Valid {
		iss.SourceURL = r.ExternalURL.String
	}
	if r.SyncedAt.Valid {
		t := parseTime(r.SyncedAt.String)
		iss.SyncedAt = &t
	}
	return iss, nil
}

func fromIssue(iss issue.Issue) (issueRow, error) {
	labels, err := marshalStrings(iss.Labels)
	if err != nil {
		return issueRow{}, fmt.Errorf("marshal labels: %w", err)
	}
	r := issueRow{
		ID:          iss.ID,
		ProjectID:   iss.ProjectID,
		Title:       iss.Title,
		Description: iss.Description,
		Status:      string(iss.Status),
		Priority:    iss.Priority.String(),
		Assignee:    iss.Assignee,
		Labels:      labels,
		Source:      iss.Source,
		CreatedAt:   formatTime(iss.CreatedAt),
		UpdatedAt:   formatTime(iss.UpdatedAt),
	}
	if iss.DueDate != nil {
		r.DueDate = sql.NullString{String: formatTime(*iss.DueDate), Valid: true}
	}
	if iss.ExternalID != "" {
		r.ExternalID = sql.NullString{String: iss.ExternalID, Valid: true}
	}
	if iss.SourceURL != "" {
		r.ExternalURL = sql.NullString{String: iss.SourceURL, Valid: true}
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

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, s)
	return t
}
