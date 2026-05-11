package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/job"
)

// Enqueue inserts a Queued row, returning the existing non-terminal row
// on idempotency conflict instead of creating a duplicate.
func (r *Repository) Enqueue(ctx context.Context, j job.Job) (job.Job, error) {
	if j.Idempotency == "" {
		return job.Job{}, errors.New("idempotency is required")
	}
	if j.MaxAttempts <= 0 {
		j.MaxAttempts = job.DefaultMaxAttempts
	}
	payload := j.Payload
	if len(payload) == 0 {
		payload = []byte("{}")
	}

	const insertSQL = `
		INSERT INTO orc_jobs (
			idempotency, kind, payload, lock_key,
			status, priority, attempt, max_attempts, claimable_at, expires_at,
			created_at, updated_at
		) VALUES ($1, $2, $3, NULLIF($4, ''), 'QUEUED', $5, 1, $6, $7, $8, now(), now())
		ON CONFLICT (idempotency)
			WHERE status IN ('QUEUED', 'RUNNING')
			DO NOTHING
		RETURNING ` + jobColumns

	row := r.pg.Conn(ctx).QueryRowContext(ctx, insertSQL,
		j.Idempotency, string(j.Kind), payload, j.LockKey, j.Priority, j.MaxAttempts,
		j.ClaimableAt, j.ExpiresAt,
	)
	got, err := scanJob(row)
	if err == nil {
		return got, nil
	}
	if !errors.Is(err, sql.ErrNoRows) && !isScanNoRows(err) {
		return job.Job{}, fmt.Errorf("insert job: %w", err)
	}

	// Key collided with a non-terminal row — return the existing one.
	const selectSQL = `SELECT ` + jobColumns + `
		FROM orc_jobs
		WHERE idempotency = $1 AND status IN ('QUEUED', 'RUNNING')
		LIMIT 1`
	existing, err := scanJob(r.pg.Conn(ctx).QueryRowContext(ctx, selectSQL, j.Idempotency))
	if err != nil {
		return job.Job{}, fmt.Errorf("load existing job for idempotency: %w", err)
	}
	return existing, nil
}

// isScanNoRows unwraps the "scan job: ..." error that scanJob returns
// when the underlying Scan saw sql.ErrNoRows.
func isScanNoRows(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}
