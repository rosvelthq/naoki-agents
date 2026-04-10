package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/core/ports/output"
)

// Compile-time interface check.
var _ output.IssueEventStore = (*EventStore)(nil)

// EventStore implements output.IssueEventStore backed by SQLite.
type EventStore struct {
	db *sql.DB
}

// NewEventStore creates a new EventStore.
func NewEventStore(db *sql.DB) *EventStore {
	return &EventStore{db: db}
}

func (s *EventStore) Store(ctx context.Context, evt output.IssueEvent) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO issue_events (id, issue_id, project_id, event_type, payload, created_at)
		VALUES (?, ?, ?, ?, ?, ?)`,
		evt.ID, evt.IssueID, evt.ProjectID, evt.EventType, evt.Payload,
		formatTime(evt.CreatedAt),
	)
	if err != nil {
		return fmt.Errorf("store event: %w", err)
	}
	return nil
}

func (s *EventStore) ListByProject(ctx context.Context, projectID string, opts output.EventQueryOptions) ([]output.IssueEvent, error) {
	query := `SELECT id, issue_id, project_id, event_type, payload, created_at
		FROM issue_events WHERE project_id = ?`
	args := []any{projectID}

	if opts.EventType != nil {
		query += ` AND event_type = ?`
		args = append(args, *opts.EventType)
	}
	if opts.Since != nil {
		query += ` AND created_at >= ?`
		args = append(args, formatTime(*opts.Since))
	}

	query += ` ORDER BY created_at DESC`

	limit := opts.Limit
	if limit <= 0 {
		limit = 50
	}
	query += fmt.Sprintf(` LIMIT %d`, limit)

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list events: %w", err)
	}
	defer rows.Close()

	var events []output.IssueEvent
	for rows.Next() {
		var evt output.IssueEvent
		var createdAt string
		if err := rows.Scan(&evt.ID, &evt.IssueID, &evt.ProjectID, &evt.EventType, &evt.Payload, &createdAt); err != nil {
			return nil, fmt.Errorf("scan event: %w", err)
		}
		evt.CreatedAt = parseTime(createdAt)
		events = append(events, evt)
	}
	return events, rows.Err()
}
