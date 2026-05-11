package postgresql

import (
	"context"
	"fmt"
)

// Cancel transitions any non-terminal job to FINISHED and updates the
// RUNNING log row to CANCELLED.
func (r *Repository) Cancel(ctx context.Context, jobID string) error {
	conn := r.pg.Conn(ctx)

	// Step 1: UPDATE orc_jobs → FINISHED.
	const jobSQL = `
		UPDATE orc_jobs
		SET status     = 'FINISHED',
		    updated_at = now()
		WHERE id = $1 AND status IN ('QUEUED', 'RUNNING')`

	if _, err := conn.ExecContext(ctx, jobSQL, jobID); err != nil {
		return fmt.Errorf("cancel job: %w", err)
	}

	// Step 2: UPDATE orc_job_logs → CANCELLED (may be a no-op if the job
	// was QUEUED and had no RUNNING log row).
	const logSQL = `
		UPDATE orc_job_logs
		SET status      = 'CANCELLED',
		    finished_at = now()
		WHERE job_id = $1 AND status = 'RUNNING'`

	if _, err := conn.ExecContext(ctx, logSQL, jobID); err != nil {
		return fmt.Errorf("cancel job log: %w", err)
	}
	return nil
}
