package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/core/domain/issue"
	"naokiagents/core/ports/output"
)

// Compile-time interface check.
var _ output.IssueStore = (*Store)(nil)

// Store implements output.IssueStore backed by SQLite.
type Store struct {
	db *sql.DB
}

// New creates a new Store.
func New(db *sql.DB) *Store {
	return &Store{db: db}
}

const issueColumns = `id, isstracker_id, external_id, title, description, status, priority, assignee, due_date, labels, comments, external_updated_at, synced_at, created_at, updated_at`

func scanIssueRow(sc interface{ Scan(...any) error }) (issueRow, error) {
	var row issueRow
	err := sc.Scan(
		&row.ID, &row.IssTrackerID, &row.ExternalID, &row.Title, &row.Description,
		&row.Status, &row.Priority, &row.Assignee, &row.DueDate,
		&row.Labels, &row.Comments, &row.ExternalUpdatedAt,
		&row.SyncedAt, &row.CreatedAt, &row.UpdatedAt,
	)
	return row, err
}

func (s *Store) Upsert(ctx context.Context, iss *issue.Issue) error {
	row, err := fromIssue(iss)
	if err != nil {
		return fmt.Errorf("map issue: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `
		INSERT INTO issues (`+issueColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (isstracker_id, external_id) DO UPDATE SET
			title = excluded.title,
			description = excluded.description,
			status = excluded.status,
			priority = excluded.priority,
			assignee = excluded.assignee,
			due_date = excluded.due_date,
			labels = excluded.labels,
			comments = excluded.comments,
			external_updated_at = excluded.external_updated_at,
			synced_at = excluded.synced_at,
			updated_at = excluded.updated_at`,
		row.ID, row.IssTrackerID, row.ExternalID, row.Title, row.Description,
		row.Status, row.Priority, row.Assignee, row.DueDate,
		row.Labels, row.Comments, row.ExternalUpdatedAt,
		row.SyncedAt, row.CreatedAt, row.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert issue: %w", err)
	}
	return nil
}

func (s *Store) GetByID(ctx context.Context, id string) (*issue.Issue, error) {
	row, err := scanIssueRow(s.db.QueryRowContext(ctx, `
		SELECT `+issueColumns+` FROM issues WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get issue by id: %w", err)
	}
	return toIssue(row)
}

func (s *Store) GetByExternalID(ctx context.Context, issTrackerID, externalID string) (*issue.Issue, error) {
	row, err := scanIssueRow(s.db.QueryRowContext(ctx, `
		SELECT `+issueColumns+` FROM issues WHERE isstracker_id = ? AND external_id = ?`,
		issTrackerID, externalID))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get issue by external id: %w", err)
	}
	return toIssue(row)
}

func (s *Store) ListByTracker(ctx context.Context, issTrackerID string) ([]*issue.Issue, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+issueColumns+`
		FROM issues WHERE isstracker_id = ?
		ORDER BY created_at DESC`, issTrackerID,
	)
	if err != nil {
		return nil, fmt.Errorf("list issues by tracker: %w", err)
	}
	defer rows.Close()

	var issues []*issue.Issue
	for rows.Next() {
		row, err := scanIssueRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan issue: %w", err)
		}
		iss, err := toIssue(row)
		if err != nil {
			return nil, fmt.Errorf("map issue: %w", err)
		}
		issues = append(issues, iss)
	}
	return issues, rows.Err()
}

func (s *Store) ListByStatus(ctx context.Context, issTrackerID string, status issue.Status) ([]*issue.Issue, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT `+issueColumns+`
		FROM issues WHERE isstracker_id = ? AND status = ?
		ORDER BY created_at DESC`, issTrackerID, string(status),
	)
	if err != nil {
		return nil, fmt.Errorf("list issues by status: %w", err)
	}
	defer rows.Close()

	var issues []*issue.Issue
	for rows.Next() {
		row, err := scanIssueRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan issue: %w", err)
		}
		iss, err := toIssue(row)
		if err != nil {
			return nil, fmt.Errorf("map issue: %w", err)
		}
		issues = append(issues, iss)
	}
	return issues, rows.Err()
}

func (s *Store) Delete(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM issues WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete issue: %w", err)
	}
	return nil
}
