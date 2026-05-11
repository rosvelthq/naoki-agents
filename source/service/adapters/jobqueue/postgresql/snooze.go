package postgresql

import (
	"context"
	"fmt"
	"time"
)

// Snooze parks a Running job until claimableAt. Transitions RUNNING → QUEUED
// and updates the RUNNING log row to SNOOZED. Does NOT consume an attempt.
func (r *Repository) Snooze(ctx context.Context, jobID string, reason string, claimableAt time.Time) error {
	conn := r.pg.Conn(ctx)

	// Step 1: UPDATE orc_jobs → QUEUED.
	const jobSQL = `
		UPDATE orc_jobs
		SET status       = 'QUEUED',
		    claimable_at = $2,
		    updated_at   = now()
		WHERE id = $1 AND status = 'RUNNING'`

	if _, err := conn.ExecContext(ctx, jobSQL, jobID, claimableAt); err != nil {
		return fmt.Errorf("snooze job: %w", err)
	}

	// Step 2: UPDATE orc_job_logs → SNOOZED.
	const logSQL = `
		UPDATE orc_job_logs
		SET status      = 'SNOOZED',
		    note        = $2,
		    finished_at = now()
		WHERE job_id = $1 AND status = 'RUNNING'`

	if _, err := conn.ExecContext(ctx, logSQL, jobID, reason); err != nil {
		return fmt.Errorf("snooze job log: %w", err)
	}
	return nil
}
