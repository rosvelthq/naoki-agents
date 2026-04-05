package event

import (
	"time"

	"naokiagents/core/domain/issue"
)

// IssueCreated is emitted after a new issue is persisted.
type IssueCreated struct {
	IssueID   string
	ProjectID string
	Title     string
	OccurredAt time.Time
}

// IssueStatusChanged is emitted after a status transition.
type IssueStatusChanged struct {
	IssueID    string
	ProjectID  string
	OldStatus  issue.Status
	NewStatus  issue.Status
	OccurredAt time.Time
}

// IssuePrioritized is emitted after an issue's priority changes.
type IssuePrioritized struct {
	IssueID     string
	ProjectID   string
	OldPriority issue.Priority
	NewPriority issue.Priority
	OccurredAt  time.Time
}

// IssueSynced is emitted after an external issue is synced into the store.
type IssueSynced struct {
	IssueID    string
	ProjectID  string
	Source     string
	ExternalID string
	OccurredAt time.Time
}
