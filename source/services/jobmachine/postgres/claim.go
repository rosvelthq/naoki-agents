package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"naokiagents/services/jobmachine"
)

// pgUniqueViolationSQLState is the Postgres SQLSTATE for unique_violation.
const pgUniqueViolationSQLState = "23505"

// claimSQL builds the single statement that claims one row. candidates is
// the WHERE body of the candidate select over orc_jobs AS q, the part that
// differs between a plain and a capped claim; workerArg is the placeholder
// of the worker id.
//
// Promoting the row, giving it a new lease and inserting the lease's RUNNING
// log are one statement, so a claim never exists without its log. Two
// claimers can still pick different rows with the same lock_key in the same
// instant (neither sees the other's uncommitted RUNNING row); the unique
// index over RUNNING lock keys makes the second one fail with 23505, which
// claim reports as ErrNoJob.
func claimSQL(candidates, workerArg string) string {
	return `
		WITH picked AS (
			SELECT q.id FROM orc_jobs AS q
			WHERE q.status = 'QUEUED'
			  AND q.claimable_at <= now()
			  AND (q.expires_at IS NULL OR q.expires_at > now())
			  AND (q.lock_key IS NULL OR NOT EXISTS (
			      SELECT 1 FROM orc_jobs AS r
			      WHERE r.status = 'RUNNING'
			        AND r.lock_key = q.lock_key
			  ))` + candidates + `
			ORDER BY q.priority DESC, q.created_at ASC
			FOR UPDATE SKIP LOCKED
			LIMIT 1
		), claimed AS (
			UPDATE orc_jobs
			SET status           = 'RUNNING',
			    lease_id         = uuidv7(),
			    last_activity_at = now(),
			    updated_at       = now()
			FROM picked
			WHERE orc_jobs.id = picked.id
			RETURNING orc_jobs.*
		), logged AS (
			INSERT INTO orc_job_logs (id, job_id, organization_id, status, locked_by, locked_key, attempt, started_at)
			SELECT claimed.lease_id, claimed.id, claimed.organization_id, 'RUNNING', ` + workerArg + `, claimed.lock_key, claimed.attempt, now()
			FROM claimed
			RETURNING id AS log_id, job_id AS log_job_id, organization_id AS log_organization_id,
			          status AS log_status, COALESCE(note, '') AS log_note, COALESCE(locked_by, '') AS log_locked_by,
			          COALESCE(locked_key, '') AS log_locked_key, attempt AS log_attempt,
			          started_at AS log_started_at, finished_at AS log_finished_at
		)
		SELECT ` + jobColumns + `,
		       log_id, log_job_id, log_organization_id, log_status, log_note, log_locked_by,
		       log_locked_key, log_attempt, log_started_at, log_finished_at
		FROM claimed, logged`
}

// claim runs one claim statement on conn and scans the job and its log.
func claim(ctx context.Context, conn interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}, query string, args ...any) (jobmachine.Job, jobmachine.JobLog, error) {
	var jr jobRow
	var lr jobLogRow
	err := conn.QueryRowContext(ctx, query, args...).Scan(append(jr.dest(), lr.dest()...)...)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || strings.Contains(err.Error(), pgUniqueViolationSQLState) {
			return jobmachine.Job{}, jobmachine.JobLog{}, jobmachine.ErrNoJob
		}
		return jobmachine.Job{}, jobmachine.JobLog{}, fmt.Errorf("claim job: %w", err)
	}
	return jr.job(), lr.log(), nil
}

// Claim atomically promotes the oldest highest-priority claimable row to
// RUNNING under a new lease and inserts that lease's RUNNING log entry.
func (r *Queue) Claim(ctx context.Context, workerID string, kinds []jobmachine.Kind) (jobmachine.Job, jobmachine.JobLog, error) {
	args := []any{workerID}
	kindFilter := ""
	if len(kinds) > 0 {
		ks := make([]string, len(kinds))
		for i, k := range kinds {
			ks[i] = string(k)
		}
		args = append(args, ks)
		kindFilter = `
			  AND q.kind = ANY($2::text[])`
	}
	return claim(ctx, r.conn(ctx), claimSQL(kindFilter, "$1"), args...)
}
