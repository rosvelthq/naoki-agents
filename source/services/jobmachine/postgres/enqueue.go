package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/lib/pq"

	"naokiagents/services/jobmachine"
)

// Enqueue inserts a Queued row, returning the existing non-terminal row
// on idempotency conflict instead of creating a duplicate.
func (r *Queue) Enqueue(ctx context.Context, j jobmachine.Job) (jobmachine.Job, error) {
	if j.Idempotency == "" {
		return jobmachine.Job{}, errors.New("idempotency is required")
	}
	if j.MaxAttempts <= 0 {
		j.MaxAttempts = jobmachine.DefaultMaxAttempts
	}
	payload := j.Payload
	if len(payload) == 0 {
		payload = []byte("{}")
	}

	keys := j.Keys
	if keys == nil {
		keys = []string{}
	}

	var orgID any
	if j.OrganizationID != "" {
		orgID = j.OrganizationID
	}

	const insertSQL = `
		INSERT INTO orc_jobs (
			organization_id, idempotency, kind, payload, lock_key,
			status, priority, attempt, max_attempts, claimable_at, expires_at,
			created_at, updated_at, keys
		) VALUES ($1, $2, $3, $4, NULLIF($5, ''), 'QUEUED', $6, 1, $7, $8, $9, now(), now(), $10::text[])
		ON CONFLICT (idempotency)
			WHERE status IN ('QUEUED', 'RUNNING')
			DO NOTHING
		RETURNING ` + jobColumns

	row := r.conn(ctx).QueryRowContext(ctx, insertSQL,
		orgID, j.Idempotency, string(j.Kind), payload, j.LockKey, j.Priority, j.MaxAttempts,
		j.ClaimableAt, j.ExpiresAt, pq.Array(keys),
	)
	got, err := scanJob(row)
	if err == nil {
		return got, nil
	}
	if !errors.Is(err, sql.ErrNoRows) && !isScanNoRows(err) {
		return jobmachine.Job{}, fmt.Errorf("insert job: %w", err)
	}

	// Key collided with a non-terminal row — return the existing one.
	const selectSQL = `SELECT ` + jobColumns + `
		FROM orc_jobs
		WHERE idempotency = $1 AND status IN ('QUEUED', 'RUNNING')
		LIMIT 1`
	existing, err := scanJob(r.conn(ctx).QueryRowContext(ctx, selectSQL, j.Idempotency))
	if err != nil {
		return jobmachine.Job{}, fmt.Errorf("load existing job for idempotency: %w", err)
	}
	return existing, nil
}

// isScanNoRows unwraps the "scan job: ..." error that scanJob returns
// when the underlying Scan saw sql.ErrNoRows.
func isScanNoRows(err error) bool {
	return errors.Is(err, sql.ErrNoRows)
}
