package postgresql

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/domain/job"
)

// Fail records a crash-class failure. If the row still has retry budget
// (attempt+1 < max_attempts) it returns to QUEUED with attempt
// incremented; otherwise it transitions terminally to FAILED.
//
// When the row goes terminal FAILED the kind's [job.RetryPolicy] is
// applied: retry_after and retry_max are set (if not already set) so
// the auto-redriver can pick the row up later. The policy lookup runs on
// the same connection as the UPDATE so both reads share any ambient tx.
func (r *Repository) Fail(ctx context.Context, jobID string, crashErr string) error {
	kindStr, err := r.peekRunningKind(ctx, jobID)
	if err != nil {
		return err
	}
	policy := job.PolicyFor(job.Kind(kindStr))

	var retryAfter *time.Time
	if policy.IsEnabled() {
		t := nowUTC().Add(policy.Backoff)
		retryAfter = &t
	}

	const sqlTpl = `
		UPDATE jobs
		SET attempt = attempt + 1,
		    note = $2,
		    status = CASE
		        WHEN attempt + 1 < max_attempts THEN 'QUEUED'
		        ELSE 'FAILED'
		    END,
		    locked_by = NULL,
		    locked_at = NULL,
		    completed_at = CASE
		        WHEN attempt + 1 < max_attempts THEN NULL
		        ELSE now()
		    END,
		    retry_after = CASE
		        WHEN attempt + 1 >= max_attempts AND retry_after IS NULL THEN $3
		        ELSE retry_after
		    END,
		    retry_max = CASE
		        WHEN attempt + 1 >= max_attempts AND retry_max = 0 THEN $4
		        ELSE retry_max
		    END,
		    updated_at = now()
		WHERE id = $1 AND status = 'RUNNING'`
	if _, err := r.pg.Conn(ctx).ExecContext(ctx, sqlTpl, jobID, crashErr, retryAfter, policy.Max); err != nil {
		return fmt.Errorf("fail job: %w", err)
	}
	return nil
}

// peekRunningKind SELECTs the kind of the RUNNING row identified by
// jobID on the same connection (possibly within an ambient tx). Returns
// an empty string — not an error — when no RUNNING row is found; the
// subsequent UPDATE will then be a no-op.
func (r *Repository) peekRunningKind(ctx context.Context, jobID string) (string, error) {
	const q = `SELECT kind FROM jobs WHERE id = $1 AND status = 'RUNNING'`
	var kind string
	row := r.pg.Conn(ctx).QueryRowContext(ctx, q, jobID)
	if err := row.Scan(&kind); err != nil {
		// sql.ErrNoRows is expected when the row is already non-RUNNING.
		return "", nil
	}
	return kind, nil
}
