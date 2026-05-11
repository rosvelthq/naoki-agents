package postgresql

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/domain/job"
)

// Complete transitions a Running job to FINISHED and updates the RUNNING
// log row with the log-level terminal status.
func (r *Repository) Complete(ctx context.Context, jobID string, logStatus job.LogStatus, note string, result json.RawMessage) error {
	if len(result) == 0 {
		result = json.RawMessage("{}")
	}
	conn := r.pg.Conn(ctx)

	// Step 1: UPDATE orc_jobs → FINISHED.
	const jobSQL = `
		UPDATE orc_jobs
		SET status     = 'FINISHED',
		    result     = $2,
		    updated_at = now()
		WHERE id = $1
		  AND status IN ('RUNNING', 'QUEUED')`

	if _, err := conn.ExecContext(ctx, jobSQL, jobID, result); err != nil {
		return fmt.Errorf("complete job: %w", err)
	}

	// Step 2: UPDATE orc_job_logs → terminal status.
	const logSQL = `
		UPDATE orc_job_logs
		SET status      = $2,
		    note        = $3,
		    finished_at = now()
		WHERE job_id = $1 AND status = 'RUNNING'`

	if _, err := conn.ExecContext(ctx, logSQL, jobID, string(logStatus), note); err != nil {
		return fmt.Errorf("complete job log: %w", err)
	}
	return nil
}
