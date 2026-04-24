package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/job"
)

// Enqueue inserts a Queued row, returning the existing non-terminal row
// on idempotency-key conflict instead of creating a duplicate. The
// canonical pattern — INSERT ... ON CONFLICT DO NOTHING RETURNING, with
// a SELECT fallback — avoids side-effecting the existing row (no
// updated_at bump on a no-op re-enqueue).
func (r *Repository) Enqueue(ctx context.Context, j job.Job) (job.Job, error) {
	if !j.Kind.IsValid() {
		return job.Job{}, errors.New("invalid job kind")
	}
	if j.IdempotencyKey == "" {
		return job.Job{}, errors.New("idempotencyKey is required")
	}
	if j.MaxAttempts <= 0 {
		j.MaxAttempts = job.DefaultMaxAttempts
	}
	payload := j.Payload
	if len(payload) == 0 {
		payload = []byte("{}")
	}

	// NULLIF is how we map an empty LockKey onto a SQL NULL — the partial
	// index on (lock_key) WHERE status='RUNNING' skips NULLs entirely, so
	// the no-lock path stays as cheap as before.
	const insertSQL = `
		INSERT INTO jobs (
			kind, payload, idempotency_key, lock_key,
			status, attempt, max_attempts, created_at, updated_at
		) VALUES ($1, $2, $3, NULLIF($4, ''), 'QUEUED', 0, $5, now(), now())
		ON CONFLICT (idempotency_key)
			WHERE idempotency_key IS NOT NULL AND status IN ('QUEUED', 'RUNNING')
			DO NOTHING
		RETURNING ` + jobColumns

	row := r.pg.Conn(ctx).QueryRowContext(ctx, insertSQL,
		string(j.Kind), payload, j.IdempotencyKey, j.LockKey, j.MaxAttempts,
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
		FROM jobs
		WHERE idempotency_key = $1 AND status IN ('QUEUED', 'RUNNING')
		LIMIT 1`
	existing, err := scanJob(r.pg.Conn(ctx).QueryRowContext(ctx, selectSQL, j.IdempotencyKey))
	if err != nil {
		return job.Job{}, fmt.Errorf("load existing job for idempotency key: %w", err)
	}
	return existing, nil
}

// isScanNoRows unwraps the "scan job: ..." error that scanJob returns
// when the underlying Scan saw sql.ErrNoRows. Kept local because scanJob
// wraps the error for readability elsewhere.
func isScanNoRows(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}
