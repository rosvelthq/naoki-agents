package output

import (
	"context"
	"time"
)

// IssueEvent is a stored domain event for auditing and querying.
type IssueEvent struct {
	ID        string
	IssueID   string
	ProjectID string
	EventType string // "created", "status_changed", "priority_changed", "synced"
	Payload   string // JSON
	CreatedAt time.Time
}

// IssueEventStore persists and queries domain events for issues.
type IssueEventStore interface {
	Store(ctx context.Context, evt IssueEvent) error
	ListByProject(ctx context.Context, projectID string, opts EventQueryOptions) ([]IssueEvent, error)
}

// EventQueryOptions constrains event queries.
type EventQueryOptions struct {
	EventType *string    // filter by event type
	Since     *time.Time // only events after this time
	Limit     int        // 0 means default (50)
}
