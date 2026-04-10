package sqlite

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"naokiagents/core/domain/project"
)

type projectRow struct {
	ID         string
	AccountID  string
	Name       string
	BaseBranch string
	CreatedAt  string
	UpdatedAt  string
}

type repositoryRow struct {
	ID        string
	ProjectID string
	LocalPath string
	Remote    string
	CreatedAt string
	UpdatedAt string
}

type isstrackerRow struct {
	ID                  string
	ProjectID           string
	Adapter             string
	DashboardID         string
	AgentAssigneeValue  sql.NullString
	ProcessableStatuses string // JSON array
	Enabled             bool
	CreatedAt           string
	UpdatedAt           string
}

func toProject(pr projectRow, repos []repositoryRow, trackers []isstrackerRow) *project.Project {
	p := &project.Project{
		ID:            pr.ID,
		AccountID:     pr.AccountID,
		Name:          pr.Name,
		BaseBranch:    pr.BaseBranch,
		Repositories:  make([]project.Repository, 0, len(repos)),
		IssueTrackers: make([]project.IssueTrackerRef, 0, len(trackers)),
	}

	for _, r := range repos {
		p.Repositories = append(p.Repositories, project.Repository{
			ID:        r.ID,
			LocalPath: r.LocalPath,
			Remote:    r.Remote,
		})
	}

	for _, t := range trackers {
		ref := project.IssueTrackerRef{
			ID:          t.ID,
			Type:        t.Adapter,
			DashboardID: t.DashboardID,
			Enabled:     t.Enabled,
		}
		if t.AgentAssigneeValue.Valid {
			ref.AgentAssigneeValue = t.AgentAssigneeValue.String
		}
		if statuses, err := unmarshalStrings(t.ProcessableStatuses); err == nil {
			ref.ProcessableStatuses = statuses
		}
		p.IssueTrackers = append(p.IssueTrackers, ref)
	}

	return p
}

func fromProject(p *project.Project) projectRow {
	now := formatTime(time.Now())
	return projectRow{
		ID:         p.ID,
		AccountID:  p.AccountID,
		Name:       p.Name,
		BaseBranch: p.BaseBranch,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
}

func fromRepository(r project.Repository, projectID string) repositoryRow {
	now := formatTime(time.Now())
	return repositoryRow{
		ID:        r.ID,
		ProjectID: projectID,
		LocalPath: r.LocalPath,
		Remote:    r.Remote,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func fromIssueTracker(t project.IssueTrackerRef, projectID string) (isstrackerRow, error) {
	statuses, err := marshalStrings(t.ProcessableStatuses)
	if err != nil {
		return isstrackerRow{}, fmt.Errorf("marshal processable statuses: %w", err)
	}
	now := formatTime(time.Now())
	row := isstrackerRow{
		ID:                  t.ID,
		ProjectID:           projectID,
		Adapter:             t.Type,
		DashboardID:         t.DashboardID,
		ProcessableStatuses: statuses,
		Enabled:             t.Enabled,
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	if t.AgentAssigneeValue != "" {
		row.AgentAssigneeValue = sql.NullString{String: t.AgentAssigneeValue, Valid: true}
	}
	return row, nil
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

type directiveRow struct {
	ID          string
	ProjectID   string
	Kind        string
	Name        string
	Description string
	ApplyRules  string
	Content     string
	CreatedAt   string
	UpdatedAt   string
}

func fromDirective(d project.Directive, projectID string) directiveRow {
	now := formatTime(time.Now())
	return directiveRow{
		ID:          d.ID,
		ProjectID:   projectID,
		Kind:        string(d.Kind),
		Name:        d.Name,
		Description: d.Description,
		ApplyRules:  d.ApplyRules,
		Content:     d.Content,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

func toDirective(dr directiveRow) project.Directive {
	return project.Directive{
		ID:          dr.ID,
		ProjectID:   dr.ProjectID,
		Kind:        project.DirectiveKind(dr.Kind),
		Name:        dr.Name,
		Description: dr.Description,
		ApplyRules:  dr.ApplyRules,
		Content:     dr.Content,
	}
}
