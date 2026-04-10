package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"naokiagents/core/domain/issue"
	"naokiagents/core/ports/output"
)

// Compile-time interface check.
var _ output.InternalIssueRepository = (*Repository)(nil)

// Repository implements output.InternalIssueRepository backed by SQLite.
type Repository struct {
	db *sql.DB
}

// New creates a new Repository.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

const internalIssueColumns = `id, project_id, title, description, status, priority, labels, due_date, assignee, created_at, updated_at, source, external_id, external_url, synced_at`

func scanIssueRow(sc interface{ Scan(...any) error }) (issueRow, error) {
	var row issueRow
	err := sc.Scan(
		&row.ID, &row.ProjectID, &row.Title, &row.Description,
		&row.Status, &row.Priority, &row.Labels, &row.DueDate,
		&row.Assignee, &row.CreatedAt, &row.UpdatedAt,
		&row.Source, &row.ExternalID, &row.ExternalURL, &row.SyncedAt,
	)
	return row, err
}

func (r *Repository) Create(ctx context.Context, iss issue.Issue) error {
	row, err := fromIssue(iss)
	if err != nil {
		return fmt.Errorf("map issue: %w", err)
	}
	_, err = r.db.ExecContext(ctx, `
		INSERT INTO internal_issues (`+internalIssueColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		row.ID, row.ProjectID, row.Title, row.Description,
		row.Status, row.Priority, row.Labels, row.DueDate,
		row.Assignee, row.CreatedAt, row.UpdatedAt,
		row.Source, row.ExternalID, row.ExternalURL, row.SyncedAt,
	)
	if err != nil {
		return fmt.Errorf("create issue: %w", err)
	}
	return nil
}

func (r *Repository) Get(ctx context.Context, id string) (issue.Issue, error) {
	row, err := scanIssueRow(r.db.QueryRowContext(ctx, `
		SELECT `+internalIssueColumns+` FROM internal_issues WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return issue.Issue{}, fmt.Errorf("issue not found: %s", id)
	}
	if err != nil {
		return issue.Issue{}, fmt.Errorf("get issue by id: %w", err)
	}
	return toIssue(row)
}

func (r *Repository) Update(ctx context.Context, iss issue.Issue) error {
	row, err := fromIssue(iss)
	if err != nil {
		return fmt.Errorf("map issue: %w", err)
	}
	res, err := r.db.ExecContext(ctx, `
		UPDATE internal_issues SET
			title = ?, description = ?, status = ?, priority = ?,
			labels = ?, due_date = ?, assignee = ?, updated_at = ?,
			source = ?, external_id = ?, external_url = ?, synced_at = ?
		WHERE id = ?`,
		row.Title, row.Description, row.Status, row.Priority,
		row.Labels, row.DueDate, row.Assignee, row.UpdatedAt,
		row.Source, row.ExternalID, row.ExternalURL, row.SyncedAt,
		row.ID,
	)
	if err != nil {
		return fmt.Errorf("update issue: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("issue not found: %s", iss.ID)
	}
	return nil
}

func (r *Repository) Delete(ctx context.Context, id string) error {
	res, err := r.db.ExecContext(ctx, `DELETE FROM internal_issues WHERE id = ?`, id)
	if err != nil {
		return fmt.Errorf("delete issue: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("issue not found: %s", id)
	}
	return nil
}

func (r *Repository) ListByProject(ctx context.Context, projectID string, opts output.ListIssuesOptions) ([]issue.Issue, error) {
	query := `SELECT ` + internalIssueColumns + ` FROM internal_issues WHERE project_id = ?`
	args := []any{projectID}

	filter := opts.Filter
	if filter.Status != nil {
		query += ` AND status = ?`
		args = append(args, string(*filter.Status))
	}
	if filter.Priority != nil {
		query += ` AND priority = ?`
		args = append(args, filter.Priority.String())
	}
	if filter.Assignee != nil {
		query += ` AND assignee = ?`
		args = append(args, *filter.Assignee)
	}
	if filter.Label != nil {
		query += ` AND labels LIKE ?`
		args = append(args, `%`+escLike(*filter.Label)+`%`)
	}
	if filter.Search != nil && *filter.Search != "" {
		term := `%` + escLike(*filter.Search) + `%`
		query += ` AND (title LIKE ? ESCAPE '\' OR description LIKE ? ESCAPE '\')`
		args = append(args, term, term)
	}
	if filter.DueFrom != nil {
		query += ` AND due_date >= ?`
		args = append(args, formatTime(*filter.DueFrom))
	}
	if filter.DueTo != nil {
		query += ` AND due_date <= ?`
		args = append(args, formatTime(*filter.DueTo))
	}

	// Cursor-based pagination: skip issues with id <= cursor.
	// IDs are hex strings so lexicographic ordering works as a stable cursor.
	if opts.Cursor != "" {
		query += ` AND id > ?`
		args = append(args, opts.Cursor)
	}

	// Sort order.
	switch opts.Sort {
	case output.SortByUpdatedAt:
		query += ` ORDER BY updated_at DESC, id ASC`
	case output.SortByDueDate:
		query += ` ORDER BY due_date ASC NULLS LAST, id ASC`
	case output.SortByPriority:
		query += ` ORDER BY priority DESC, id ASC`
	default:
		query += ` ORDER BY created_at DESC, id ASC`
	}

	if opts.Limit > 0 {
		query += fmt.Sprintf(` LIMIT %d`, opts.Limit)
	}

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list issues: %w", err)
	}
	defer rows.Close()

	var issues []issue.Issue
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

func (r *Repository) GetByExternalID(ctx context.Context, projectID, source, externalID string) (issue.Issue, error) {
	row, err := scanIssueRow(r.db.QueryRowContext(ctx, `
		SELECT `+internalIssueColumns+`
		FROM internal_issues
		WHERE project_id = ? AND source = ? AND external_id = ?`,
		projectID, source, externalID))
	if err == sql.ErrNoRows {
		return issue.Issue{}, fmt.Errorf("issue not found: project=%s source=%s external=%s", projectID, source, externalID)
	}
	if err != nil {
		return issue.Issue{}, fmt.Errorf("get issue by external id: %w", err)
	}
	return toIssue(row)
}

func (r *Repository) CountByStatus(ctx context.Context, projectID string) (map[issue.Status]int, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT status, COUNT(*) FROM internal_issues
		WHERE project_id = ?
		GROUP BY status`, projectID)
	if err != nil {
		return nil, fmt.Errorf("count by status: %w", err)
	}
	defer rows.Close()

	counts := make(map[issue.Status]int)
	for rows.Next() {
		var status string
		var count int
		if err := rows.Scan(&status, &count); err != nil {
			return nil, fmt.Errorf("scan status count: %w", err)
		}
		counts[issue.Status(status)] = count
	}
	return counts, rows.Err()
}

// escLike escapes SQL LIKE wildcards in s.
func escLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}
