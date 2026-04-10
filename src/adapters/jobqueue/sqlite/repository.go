package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/core/domain/job"
	"naokiagents/core/ports/output"
)

// Compile-time interface check.
var _ output.JobQueue = (*Repository)(nil)

// Repository implements output.JobQueue backed by SQLite.
type Repository struct {
	db *sql.DB
}

// New creates a new Repository.
func New(db *sql.DB) *Repository {
	return &Repository{db: db}
}

const jobColumns = `id, issue_id, internal_issue_id, project_id, status, phase, priority, created_at, updated_at, started_at, completed_at, error, tokens_used, retry_count, locked_by, locked_at, complexity_tier, escalation_count, failure_count, return_reason, repository_ids, parent_job_id`

func scanJobRow(sc interface{ Scan(...any) error }) (jobRow, error) {
	var row jobRow
	err := sc.Scan(
		&row.ID, &row.IssueID, &row.InternalIssueID, &row.ProjectID, &row.Status, &row.Phase, &row.Priority,
		&row.CreatedAt, &row.UpdatedAt, &row.StartedAt, &row.CompletedAt, &row.Error,
		&row.TokensUsed, &row.RetryCount, &row.LockedBy, &row.LockedAt,
		&row.ComplexityTier, &row.EscalationCount, &row.FailureCount, &row.ReturnReason,
		&row.RepositoryIDs, &row.ParentJobID,
	)
	return row, err
}

func (r *Repository) Enqueue(ctx context.Context, j *job.Job) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin enqueue tx: %w", err)
	}
	defer tx.Rollback()

	row := fromJob(j)
	_, err = tx.ExecContext(ctx, `
		INSERT INTO jobs (id, issue_id, internal_issue_id, project_id, status, phase, priority, created_at, updated_at, started_at, completed_at, error, tokens_used, retry_count, complexity_tier, escalation_count, failure_count, return_reason, repository_ids, parent_job_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		row.ID, row.IssueID, row.InternalIssueID, row.ProjectID, row.Status, row.Phase, row.Priority,
		row.CreatedAt, row.UpdatedAt, row.StartedAt, row.CompletedAt, row.Error,
		row.TokensUsed, row.RetryCount, row.ComplexityTier, row.EscalationCount,
		row.FailureCount, row.ReturnReason, row.RepositoryIDs, row.ParentJobID,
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

	row, err := scanJobRow(tx.QueryRowContext(ctx, `
		UPDATE jobs SET status = 'running', started_at = datetime('now'), locked_at = datetime('now'), updated_at = datetime('now')
		WHERE id = (
			SELECT id FROM jobs WHERE status = 'pending'
			ORDER BY priority DESC, created_at ASC
			LIMIT 1
		)
		RETURNING `+jobColumns))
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
			project_id = ?, internal_issue_id = ?, status = ?, phase = ?, priority = ?,
			started_at = ?, completed_at = ?, error = ?,
			tokens_used = ?, retry_count = ?,
			complexity_tier = ?, escalation_count = ?, failure_count = ?,
			return_reason = ?, repository_ids = ?, parent_job_id = ?,
			updated_at = ?
		WHERE id = ?`,
		row.ProjectID, row.InternalIssueID, row.Status, row.Phase, row.Priority,
		row.StartedAt, row.CompletedAt, row.Error,
		row.TokensUsed, row.RetryCount,
		row.ComplexityTier, row.EscalationCount, row.FailureCount,
		row.ReturnReason, row.RepositoryIDs, row.ParentJobID,
		row.UpdatedAt, row.ID,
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
	row, err := scanJobRow(r.db.QueryRowContext(ctx, `
		SELECT `+jobColumns+` FROM jobs WHERE id = ?`, id))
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
	row, err := scanJobRow(r.db.QueryRowContext(ctx, `
		SELECT `+jobColumns+`
		FROM jobs WHERE issue_id = ? AND status IN ('pending', 'running')
		LIMIT 1`, issueID))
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

func (r *Repository) GetByIssueIDAndProject(ctx context.Context, issueID, projectID string) (*job.Job, error) {
	// NOTE: the unique index idx_jobs_active_issue is scoped to issue_id only
	// (no project_id). We must match that scope here, otherwise the check passes
	// but the INSERT hits the unique constraint and silently fails.
	row, err := scanJobRow(r.db.QueryRowContext(ctx, `
		SELECT `+jobColumns+`
		FROM jobs WHERE (issue_id = ? OR internal_issue_id = ?) AND status IN ('pending', 'running')
		LIMIT 1`, issueID, issueID))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get job by issue id and project: %w", err)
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

func (r *Repository) ListByIssueID(ctx context.Context, issueID string) ([]*job.Job, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+jobColumns+`
		FROM jobs WHERE issue_id = ?
		ORDER BY created_at DESC`, issueID,
	)
	if err != nil {
		return nil, fmt.Errorf("list jobs by issue: %w", err)
	}
	defer rows.Close()

	var jobs []*job.Job
	for rows.Next() {
		row, err := scanJobRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan job by issue: %w", err)
		}
		jobs = append(jobs, toJob(row))
	}
	return jobs, rows.Err()
}

func (r *Repository) ListActive(ctx context.Context) ([]*job.Job, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+jobColumns+`
		FROM jobs WHERE status IN ('pending', 'running')
		ORDER BY priority DESC, created_at ASC`,
	)
	if err != nil {
		return nil, fmt.Errorf("list active jobs: %w", err)
	}
	defer rows.Close()

	var jobs []*job.Job
	for rows.Next() {
		row, err := scanJobRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan active job: %w", err)
		}
		jobs = append(jobs, toJob(row))
	}
	return jobs, rows.Err()
}

func (r *Repository) ListSubJobs(ctx context.Context, parentJobID string) ([]*job.Job, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+jobColumns+`
		FROM jobs WHERE parent_job_id = ?
		ORDER BY created_at ASC`, parentJobID,
	)
	if err != nil {
		return nil, fmt.Errorf("list sub-jobs: %w", err)
	}
	defer rows.Close()

	var jobs []*job.Job
	for rows.Next() {
		row, err := scanJobRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan sub-job: %w", err)
		}
		jobs = append(jobs, toJob(row))
	}
	return jobs, rows.Err()
}

func (r *Repository) ListByProject(ctx context.Context, projectID string) ([]*job.Job, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT `+jobColumns+`
		FROM jobs WHERE project_id = ?
		ORDER BY priority DESC, created_at ASC`, projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("list jobs by project: %w", err)
	}
	defer rows.Close()

	var jobs []*job.Job
	for rows.Next() {
		row, err := scanJobRow(rows)
		if err != nil {
			return nil, fmt.Errorf("scan job by project: %w", err)
		}
		jobs = append(jobs, toJob(row))
	}
	return jobs, rows.Err()
}
