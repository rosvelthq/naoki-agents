package postgresql

import (
	"context"
	"fmt"
	"time"
)

// Fail records a crash-class failure. Transitions RUNNING → QUEUED (so the
// claim loop picks it back up after claimableAt) and updates the RUNNING
// log row to FAILED. Increments attempt. If attempt >= max_attempts,
// transitions to FINISHED instead (exhausted).
func (r *Repository) Fail(ctx context.Context, jobID string, crashErr string, claimableAt time.Time) error {
	conn := r.pg.Conn(ctx)

	// Step 1: UPDATE orc_jobs → QUEUED (or FINISHED if exhausted).
	const jobSQL = `
		UPDATE orc_jobs
		SET status       = CASE WHEN attempt + 1 >= max_attempts THEN 'FINISHED' ELSE 'QUEUED' END,
		    claimable_at = CASE WHEN attempt + 1 >= max_attempts THEN claimable_at ELSE $2 END,
		    attempt      = attempt + 1,
		    updated_at   = now()
		WHERE id = $1 AND status = 'RUNNING'`

	if _, err := conn.ExecContext(ctx, jobSQL, jobID, claimableAt); err != nil {
		return fmt.Errorf("fail job: %w", err)
	}

	// Step 2: UPDATE orc_job_logs → FAILED.
	const logSQL = `
		UPDATE orc_job_logs
		SET status      = 'FAILED',
		    note        = $2,
		    finished_at = now()
		WHERE job_id = $1 AND status = 'RUNNING'`

	if _, err := conn.ExecContext(ctx, logSQL, jobID, crashErr); err != nil {
		return fmt.Errorf("fail job log: %w", err)
	}
	return nil
}
