package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/core/domain/job"
	"naokiagents/core/ports"
)

// Compile-time interface check.
var _ ports.JobQueue = (*Repository)(nil)

// Repository implements ports.JobQueue backed by SQLite.
type Repository struct {
	db *sql.DB
}

// New creates a new Repository.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

func (r *Repository) Enqueue(ctx context.Context, j *job.Job) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin enqueue tx: %w", err)
	}
	defer tx.Rollback()

	row := fromJob(j)
	_, err = tx.ExecContext(ctx, `
		INSERT INTO jobs (id, issue_id, status, phase, priority, created_at, started_at, completed_at, error, tokens_used, retry_count)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		row.ID, row.IssueID, row.Status, row.Phase, row.Priority,
		row.CreatedAt, row.StartedAt, row.CompletedAt, row.Error,
		row.TokensUsed, row.RetryCount,
	)
	if err != nil {
		return fmt.Errorf("enqueue job: %w", err)
	}

	if j.Checkpoint != nil {
		if err := saveCheckpointTx(ctx, tx, j.ID, *j.Checkpoint); err != nil {
			return fmt.Errorf("enqueue checkpoint: %w", err)
		}
	}
	return tx.Commit()
}

func (r *Repository) Dequeue(ctx context.Context) (*job.Job, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("begin dequeue tx: %w", err)
	}
	defer tx.Rollback()

	var row jobRow
	err = tx.QueryRowContext(ctx, `
		UPDATE jobs SET status = 'running', started_at = datetime('now'), locked_at = datetime('now')
		WHERE id = (
			SELECT id FROM jobs WHERE status = 'pending'
			ORDER BY priority DESC, created_at ASC
			LIMIT 1
		)
		RETURNING id, issue_id, status, phase, priority, created_at, started_at, completed_at, error, tokens_used, retry_count, locked_by, locked_at`,
	).Scan(
		&row.ID, &row.IssueID, &row.Status, &row.Phase, &row.Priority,
		&row.CreatedAt, &row.StartedAt, &row.CompletedAt, &row.Error,
		&row.TokensUsed, &row.RetryCount, &row.LockedBy, &row.LockedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("dequeue job: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("commit dequeue: %w", err)
	}

	j := toJob(row)

	// Load latest checkpoint if exists.
	cp, err := r.LoadLatestCheckpoint(ctx, j.ID)
	if err != nil {
		return nil, fmt.Errorf("load checkpoint on dequeue: %w", err)
	}
	if cp != nil {
		j.Checkpoint = cp
	}

	return j, nil
}

func (r *Repository) Update(ctx context.Context, j *job.Job) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin update tx: %w", err)
	}
	defer tx.Rollback()

	row := fromJob(j)
	_, err = tx.ExecContext(ctx, `
		UPDATE jobs SET
			status = ?, phase = ?, priority = ?,
			started_at = ?, completed_at = ?, error = ?,
			tokens_used = ?, retry_count = ?
		WHERE id = ?`,
		row.Status, row.Phase, row.Priority,
		row.StartedAt, row.CompletedAt, row.Error,
		row.TokensUsed, row.RetryCount, row.ID,
	)
	if err != nil {
		return fmt.Errorf("update job: %w", err)
	}

	if j.Checkpoint != nil {
		if err := saveCheckpointTx(ctx, tx, j.ID, *j.Checkpoint); err != nil {
			return fmt.Errorf("update checkpoint: %w", err)
		}
	}
	return tx.Commit()
}

func (r *Repository) GetByID(ctx context.Context, id string) (*job.Job, error) {
	var row jobRow
	err := r.db.QueryRowContext(ctx, `
		SELECT id, issue_id, status, phase, priority, created_at, started_at, completed_at, error, tokens_used, retry_count, locked_by, locked_at
		FROM jobs WHERE id = ?`, id,
	).Scan(
		&row.ID, &row.IssueID, &row.Status, &row.Phase, &row.Priority,
		&row.CreatedAt, &row.StartedAt, &row.CompletedAt, &row.Error,
		&row.TokensUsed, &row.RetryCount, &row.LockedBy, &row.LockedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get job by id: %w", err)
	}

	j := toJob(row)
	cp, err := r.LoadLatestCheckpoint(ctx, j.ID)
	if err != nil {
		return nil, fmt.Errorf("load checkpoint: %w", err)
	}
	if cp != nil {
		j.Checkpoint = cp
	}
	return j, nil
}

func (r *Repository) GetByIssueID(ctx context.Context, issueID string) (*job.Job, error) {
	var row jobRow
	err := r.db.QueryRowContext(ctx, `
		SELECT id, issue_id, status, phase, priority, created_at, started_at, completed_at, error, tokens_used, retry_count, locked_by, locked_at
		FROM jobs WHERE issue_id = ? AND status IN ('pending', 'running')
		LIMIT 1`, issueID,
	).Scan(
		&row.ID, &row.IssueID, &row.Status, &row.Phase, &row.Priority,
		&row.CreatedAt, &row.StartedAt, &row.CompletedAt, &row.Error,
		&row.TokensUsed, &row.RetryCount, &row.LockedBy, &row.LockedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get job by issue id: %w", err)
	}

	j := toJob(row)
	cp, err := r.LoadLatestCheckpoint(ctx, j.ID)
	if err != nil {
		return nil, fmt.Errorf("load checkpoint: %w", err)
	}
	if cp != nil {
		j.Checkpoint = cp
	}
	return j, nil
}

func (r *Repository) ListActive(ctx context.Context) ([]*job.Job, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, issue_id, status, phase, priority, created_at, started_at, completed_at, error, tokens_used, retry_count, locked_by, locked_at
		FROM jobs WHERE status IN ('pending', 'running')
		ORDER BY priority DESC, created_at ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list active jobs: %w", err)
	}
	defer rows.Close()

	var jobs []*job.Job
	for rows.Next() {
		var row jobRow
		if err := rows.Scan(
			&row.ID, &row.IssueID, &row.Status, &row.Phase, &row.Priority,
			&row.CreatedAt, &row.StartedAt, &row.CompletedAt, &row.Error,
			&row.TokensUsed, &row.RetryCount, &row.LockedBy, &row.LockedAt,
		); err != nil {
			return nil, fmt.Errorf("scan active job: %w", err)
		}
		jobs = append(jobs, toJob(row))
	}
	return jobs, rows.Err()
}
