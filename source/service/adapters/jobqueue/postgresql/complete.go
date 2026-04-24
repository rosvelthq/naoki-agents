package postgresql

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/job"
)

// Complete transitions a Running job to a terminal status. Idempotent on
// already-terminal rows: a retry after a timeout is a no-op.
func (r *Repository) Complete(ctx context.Context, jobID string, status job.Status, note string) error {
	if !status.IsTerminal() {
		return errors.New("Complete requires a terminal status")
	}
	const sql = `
		UPDATE jobs
		SET status       = $2,
		    note         = $3,
		    completed_at = now(),
		    updated_at   = now()
		WHERE id = $1
		  AND status IN ('RUNNING', 'QUEUED')`
	if _, err := r.pg.Conn(ctx).ExecContext(ctx, sql, jobID, string(status), note); err != nil {
		return fmt.Errorf("complete job: %w", err)
	}
	return nil
}
