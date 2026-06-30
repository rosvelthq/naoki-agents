package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

var _ output.ExecutionJobClaimer = (*Repository)(nil)

// ClaimExecution atomically promotes the oldest highest-priority claimable
// TICKETS_EXECUTION row that passes per-org and global RUNNING caps.
func (r *Repository) ClaimExecution(ctx context.Context, workerID string, perOrgCap, totalCap int) (job.Job, job.JobLog, error) {
	if perOrgCap <= 0 || totalCap <= 0 {
		return job.Job{}, job.JobLog{}, fmt.Errorf("claim execution: caps must be positive (perOrg=%d total=%d)", perOrgCap, totalCap)
	}

	conn := r.pg.Conn(ctx)

	claimSQL := `
		UPDATE orc_jobs
		SET status            = 'RUNNING',
		    last_activity_at  = now(),
		    updated_at        = now()
		WHERE id = (
			SELECT q.id FROM orc_jobs AS q
			WHERE q.status = 'QUEUED'
			  AND q.kind = 'TICKETS_EXECUTION'
			  AND q.claimable_at <= now()
			  AND (q.expires_at IS NULL OR q.expires_at > now())
			  AND (q.lock_key IS NULL OR NOT EXISTS (
			      SELECT 1 FROM orc_job_logs AS r
			      WHERE r.status = 'RUNNING'
			        AND r.locked_key = q.lock_key
			  ))
			  AND (
			      SELECT COUNT(*) FROM orc_jobs AS gr
			      WHERE gr.status = 'RUNNING' AND gr.kind = 'TICKETS_EXECUTION'
			  ) < $1
			  AND EXISTS (
			      SELECT 1
			      FROM tkt_tickets AS t
			      JOIN tkt_trackers AS tt ON tt.organization_id = t.organization_id AND tt.id = t.ticket_tracker_id
			      JOIN prj_projects AS p ON p.organization_id = tt.organization_id AND p.id = tt.project_id
			      WHERE ` + executionTicketJoinCondition("q", "t") + `
			        AND (` + executionOrgRunningCountSubquery("p") + `) < $2
			  )
			ORDER BY q.priority DESC, q.created_at ASC
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		RETURNING ` + jobColumns

	row := conn.QueryRowContext(ctx, claimSQL, totalCap, perOrgCap)
	got, err := scanJob(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return job.Job{}, job.JobLog{}, output.ErrNoJob
		}
		if strings.Contains(err.Error(), pgUniqueViolationSQLState) {
			return job.Job{}, job.JobLog{}, output.ErrNoJob
		}
		return job.Job{}, job.JobLog{}, fmt.Errorf("claim execution job: %w", err)
	}

	var orgID any
	if got.OrganizationID != "" {
		orgID = got.OrganizationID
	}

	const logSQL = `
		INSERT INTO orc_job_logs (job_id, organization_id, status, locked_by, locked_key, attempt, started_at)
		VALUES ($1, $2, 'RUNNING', $3, $4, $5, now())
		RETURNING ` + jobLogColumns

	logRow := conn.QueryRowContext(ctx, logSQL, got.ID, orgID, workerID, got.LockKey, got.Attempt)
	logEntry, err := scanJobLog(logRow)
	if err != nil {
		return job.Job{}, job.JobLog{}, fmt.Errorf("insert execution job log: %w", err)
	}

	return got, logEntry, nil
}
