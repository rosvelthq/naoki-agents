package postgres

import (
	"context"
	"fmt"
)

// Cancel moves any non-terminal job to FINISHED, whoever holds it, and
// closes its RUNNING log (if it was running) as CANCELLED, in one
// statement. The worker that held it then gets ErrLeaseLost on its own
// closing write.
func (r *Queue) Cancel(ctx context.Context, jobID string) error {
	const cancelSQL = `
		WITH j AS (
			UPDATE orc_jobs
			SET status     = 'FINISHED',
			    updated_at = now()
			WHERE id = $1 AND status IN ('QUEUED', 'RUNNING')
			RETURNING id
		)
		UPDATE orc_job_logs
		SET status      = 'CANCELLED',
		    finished_at = now()
		WHERE job_id IN (SELECT id FROM j) AND status = 'RUNNING'`

	if _, err := r.conn(ctx).ExecContext(ctx, cancelSQL, jobID); err != nil {
		return fmt.Errorf("cancel job: %w", err)
	}
	return nil
}
