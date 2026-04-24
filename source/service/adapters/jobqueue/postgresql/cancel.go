package postgresql

import (
	"context"
	"fmt"
)

// Cancel transitions any non-terminal job to CANCELLED. Idempotent on
// already-terminal rows (the WHERE clause filters them out — no error).
// Running workers observe the transition via ctx.Done() at safe points;
// the queue itself does not interrupt in-flight work.
func (r *Repository) Cancel(ctx context.Context, jobID string) error {
	const sql = `
		UPDATE jobs
		SET status = 'CANCELLED',
		    completed_at = now(),
		    updated_at   = now()
		WHERE id = $1 AND status IN ('QUEUED', 'RUNNING')`
	if _, err := r.pg.Conn(ctx).ExecContext(ctx, sql, jobID); err != nil {
		return fmt.Errorf("cancel job: %w", err)
	}
	return nil
}
