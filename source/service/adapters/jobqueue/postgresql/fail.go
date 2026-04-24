package postgresql

import (
	"context"
	"fmt"
)

// Fail records a crash-class failure. If the row still has retry budget
// (attempt+1 < max_attempts) it returns to QUEUED with attempt
// incremented; otherwise it transitions terminally to FAILED.
//
// The UPDATE is a single statement so the "retry vs terminate" decision
// happens atomically on the DB side — no chance of two workers racing
// on the same crash.
func (r *Repository) Fail(ctx context.Context, jobID string, crashErr string) error {
	const sql = `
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
		    updated_at = now()
		WHERE id = $1 AND status = 'RUNNING'`
	if _, err := r.pg.Conn(ctx).ExecContext(ctx, sql, jobID, crashErr); err != nil {
		return fmt.Errorf("fail job: %w", err)
	}
	return nil
}
