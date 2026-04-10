package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/core/domain/issue"
	"naokiagents/core/ports/output"
)

// Compile-time interface check.
var _ output.IssueCommentRepository = (*CommentRepository)(nil)

// CommentRepository implements output.IssueCommentRepository backed by SQLite.
type CommentRepository struct {
	db *sql.DB
}

// NewCommentRepository creates a new CommentRepository.
func NewCommentRepository(db *sql.DB) *CommentRepository {
	return &CommentRepository{db: db}
}

const issueCommentColumns = `id, issue_id, parent_id, author, role, kind, body, created_at, updated_at`

func scanCommentRow(sc interface{ Scan(...any) error }) (commentRow, error) {
	var row commentRow
	err := sc.Scan(
		&row.ID, &row.IssueID, &row.ParentID,
		&row.Author, &row.Role, &row.Kind,
		&row.Body, &row.CreatedAt, &row.UpdatedAt,
	)
	return row, err
}

func (r *CommentRepository) Create(ctx context.Context, c issue.Comment) error {
	row := fromComment(c)
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO issue_comments (`+issueCommentColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		row.ID, row.IssueID, row.ParentID,
		row.Author, row.Role, row.Kind,
		row.Body, row.CreatedAt, row.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("create comment: %w", err)
	}
	return nil
}

func (r *CommentRepository) Get(ctx context.Context, id string) (issue.Comment, error) {
	row, err := scanCommentRow(r.db.QueryRowContext(ctx,
		`SELECT `+issueCommentColumns+` FROM issue_comments WHERE id = ?`, id))
	if err == sql.ErrNoRows {
		return issue.Comment{}, fmt.Errorf("comment not found: %s", id)
	}
	if err != nil {
		return issue.Comment{}, fmt.Errorf("get comment: %w", err)
	}
	return toComment(row), nil
}

func (r *CommentRepository) ListByIssue(ctx context.Context, issueID string, opts output.ListCommentsOptions) ([]issue.Comment, error) {
	query := `SELECT ` + issueCommentColumns + ` FROM issue_comments WHERE issue_id = ?`
	args := []any{issueID}

	query, args = applyCommentFilters(query, args, opts)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list comments: %w", err)
	}
	defer rows.Close()

	return collectComments(rows)
}

func (r *CommentRepository) ListReplies(ctx context.Context, parentID string, opts output.ListCommentsOptions) ([]issue.Comment, error) {
	query := `SELECT ` + issueCommentColumns + ` FROM issue_comments WHERE parent_id = ?`
	args := []any{parentID}

	query, args = applyCommentFilters(query, args, opts)

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list replies: %w", err)
	}
	defer rows.Close()

	return collectComments(rows)
}

func (r *CommentRepository) GetUnansweredQuestions(ctx context.Context, issueID string) ([]issue.Comment, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+issueCommentColumns+`
		FROM issue_comments q
		WHERE q.issue_id = ? AND q.kind = 'question'
		AND NOT EXISTS (
			SELECT 1 FROM issue_comments a
			WHERE a.parent_id = q.id AND a.kind = 'answer'
		)
		ORDER BY q.created_at ASC`, issueID)
	if err != nil {
		return nil, fmt.Errorf("get unanswered questions: %w", err)
	}
	defer rows.Close()

	return collectComments(rows)
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func applyCommentFilters(query string, args []any, opts output.ListCommentsOptions) (string, []any) {
	f := opts.Filter
	if f.Kind != nil {
		query += ` AND kind = ?`
		args = append(args, string(*f.Kind))
	}
	if f.Role != nil {
		query += ` AND role = ?`
		args = append(args, string(*f.Role))
	}
	if f.Since != nil {
		query += ` AND created_at >= ?`
		args = append(args, formatTime(*f.Since))
	}
	if opts.Cursor != "" {
		query += ` AND id > ?`
		args = append(args, opts.Cursor)
	}

	query += ` ORDER BY created_at ASC, id ASC`

	limit := opts.Limit
	if limit <= 0 {
		limit = 50
	}
	query += fmt.Sprintf(` LIMIT %d`, limit)

	return query, args
}

func collectComments(rows *sql.Rows) ([]issue.Comment, error) {
	var comments []issue.Comment
	for rows.Next() {
		row, err := scanCommentRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan comment: %w", err)
		}
		comments = append(comments, toComment(row))
	}
	return comments, rows.Err()
}
