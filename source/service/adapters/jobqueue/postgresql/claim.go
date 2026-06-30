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

// pgUniqueViolationSQLState is the Postgres SQLSTATE for unique_violation.
const pgUniqueViolationSQLState = "23505"

// Claim atomically promotes the oldest highest-priority claimable row to
// RUNNING and inserts a RUNNING log entry. Lock-key mutual exclusion checks
// against orc_job_logs.
func (r *Repository) Claim(ctx context.Context, workerID string, kinds []job.Kind) (job.Job, job.JobLog, error) {
	args := []any{}
	kindFilter := ""
	if len(kinds) > 0 {
		ks := make([]string, len(kinds))
		for i, k := range kinds {
			ks[i] = string(k)
		}
		args = append(args, ks)
		kindFilter = " AND kind = ANY($1::text[])"
	}

	conn := r.pg.Conn(ctx)

	claimSQL := `
		UPDATE orc_jobs
		SET status            = 'RUNNING',
		    last_activity_at  = now(),
		    updated_at        = now()
		WHERE id = (
			SELECT id FROM orc_jobs AS q
			WHERE status = 'QUEUED'` + kindFilter + `
			  AND claimable_at <= now()
			  AND (expires_at IS NULL OR expires_at > now())
			  AND (q.lock_key IS NULL OR NOT EXISTS (
			      SELECT 1 FROM orc_job_logs AS r
			      WHERE r.status = 'RUNNING'
			        AND r.locked_key = q.lock_key
			  ))
			ORDER BY priority DESC, created_at ASC
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		)
		RETURNING ` + jobColumns

	row := conn.QueryRowContext(ctx, claimSQL, args...)
	got, err := scanJob(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return job.Job{}, job.JobLog{}, output.ErrNoJob
		}
		if strings.Contains(err.Error(), pgUniqueViolationSQLState) {
			return job.Job{}, job.JobLog{}, output.ErrNoJob
		}
		return job.Job{}, job.JobLog{}, fmt.Errorf("claim job: %w", err)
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
		return job.Job{}, job.JobLog{}, fmt.Errorf("insert job log: %w", err)
	}

	return got, logEntry, nil
}
