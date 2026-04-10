package issues

import (
	"time"

	"naokiagents/core/domain/issue"
)

// ---------------------------------------------------------------------------
// Requests
// ---------------------------------------------------------------------------

type CreateIssueRequest struct {
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Priority    string   `json:"priority,omitempty"`
	Labels      []string `json:"labels,omitempty"`
	Assignee    string   `json:"assignee,omitempty"`
	DueDate     string   `json:"due_date,omitempty"`
	Source      string   `json:"source,omitempty"`
	ExternalID  string   `json:"external_id,omitempty"`
	ExternalURL string   `json:"external_url,omitempty"`
}

type ListIssuesRequest struct {
	Status   string `json:"status,omitempty"`
	Priority string `json:"priority,omitempty"`
	Assignee string `json:"assignee,omitempty"`
	Label    string `json:"label,omitempty"`
	Search   string `json:"search,omitempty"`
	Sort     string `json:"sort,omitempty"`
	Cursor   string `json:"cursor,omitempty"`
	Limit    int    `json:"limit,omitempty"`
}

type UpdateIssueRequest struct {
	Title       *string  `json:"title,omitempty"`
	Description *string  `json:"description,omitempty"`
	Priority    *string  `json:"priority,omitempty"`
	Labels      []string `json:"labels,omitempty"`
	Assignee    *string  `json:"assignee,omitempty"`
	DueDate     *string  `json:"due_date,omitempty"`
}

type TransitionRequest struct {
	Status string `json:"status"`
}

// ---------------------------------------------------------------------------
// Responses
// ---------------------------------------------------------------------------

type IssueResponse struct {
	ID          string   `json:"id"`
	ProjectID   string   `json:"project_id"`
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Status      string   `json:"status"`
	Priority    string   `json:"priority"`
	Assignee    string   `json:"assignee,omitempty"`
	Labels      []string `json:"labels"`
	DueDate     string   `json:"due_date,omitempty"`
	Source      string   `json:"source"`
	ExternalID  string   `json:"external_id,omitempty"`
	ExternalURL string   `json:"external_url,omitempty"`
	SyncedAt    string   `json:"synced_at,omitempty"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
}

type ListIssuesResponse struct {
	Issues     []IssueResponse `json:"issues"`
	NextCursor string          `json:"next_cursor,omitempty"`
}

type NextIssueResponse struct {
	Issue *IssueResponse `json:"issue"`
}

func toIssueResponse(iss issue.Issue) IssueResponse {
	r := IssueResponse{
		ID:        iss.ID,
		ProjectID: iss.ProjectID,
		Title:     iss.Title,
		Status:    string(iss.Status),
		Priority:  iss.Priority.String(),
		Assignee:  iss.Assignee,
		Labels:    iss.Labels,
		Source:    iss.Source,
		CreatedAt: iss.CreatedAt.Format(time.RFC3339),
		UpdatedAt: iss.UpdatedAt.Format(time.RFC3339),
	}
	if r.Labels == nil {
		r.Labels = []string{}
	}
	if iss.Description != "" {
		r.Description = iss.Description
	}
	if iss.DueDate != nil {
		r.DueDate = iss.DueDate.Format(time.RFC3339)
	}
	if iss.ExternalID != "" {
		r.ExternalID = iss.ExternalID
	}
	if iss.SourceURL != "" {
		r.ExternalURL = iss.SourceURL
	}
	if iss.SyncedAt != nil {
		r.SyncedAt = iss.SyncedAt.Format(time.RFC3339)
	}
	return r
}
