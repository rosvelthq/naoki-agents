// Package postgresql is the Postgres adapter for the [output.JobQueue] port.
//
// It piggybacks on the existing `orc_jobs` table so the queue participates in
// the service's single transactional context: an enqueue triggered by a
// ticket transition shares the caller's tx via [postgresql.Client.Conn].
//
// Claim uses a two-statement transaction: UPDATE orc_jobs → INSERT orc_job_logs.
// Lock-key mutual exclusion checks against orc_job_logs.
package postgresql

import (
	"database/sql"
	"fmt"
	"time"

	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
)

var _ output.JobQueue = (*Repository)(nil)

type Repository struct {
	pg *postgresql.Client
}

func NewRepository(pg *postgresql.Client) *Repository {
	return &Repository{pg: pg}
}

// jobColumns is the canonical SELECT list for orc_jobs.
const jobColumns = `
	id, organization_id, idempotency, kind, status, payload, COALESCE(result, '{}'::jsonb), priority,
	lock_key, attempt, max_attempts,
	claimable_at, expires_at, created_at, last_activity_at`

// jobLogColumns is the canonical SELECT list for orc_job_logs.
const jobLogColumns = `
	id, job_id, organization_id, status, COALESCE(note, ''), COALESCE(locked_by, ''), COALESCE(locked_key, ''),
	attempt, started_at, finished_at`

// scanJob reads one row in the jobColumns order.
func scanJob(row interface {
	Scan(dest ...any) error
}) (job.Job, error) {
	var (
		j              job.Job
		kind           string
		status         string
		orgID          sql.NullString
		lockKey        sql.NullString
		result         []byte
		expiresAt      sql.NullTime
		lastActivityAt sql.NullTime
	)
	if err := row.Scan(
		&j.ID, &orgID, &j.Idempotency, &kind, &status, &j.Payload, &result, &j.Priority,
		&lockKey, &j.Attempt, &j.MaxAttempts,
		&j.ClaimableAt, &expiresAt, &j.CreatedAt, &lastActivityAt,
	); err != nil {
		return job.Job{}, fmt.Errorf("scan job: %w", err)
	}
	j.Kind = job.Kind(kind)
	j.Status = job.Status(status)
	j.Result = result
	if orgID.Valid {
		j.OrganizationID = orgID.String
	}
	if lockKey.Valid {
		j.LockKey = lockKey.String
	}
	if expiresAt.Valid {
		t := expiresAt.Time
		j.ExpiresAt = &t
	}
	if lastActivityAt.Valid {
		t := lastActivityAt.Time
		j.LastActivityAt = &t
	}
	return j, nil
}

// scanJobLog reads one row in the jobLogColumns order.
func scanJobLog(row interface {
	Scan(dest ...any) error
}) (job.JobLog, error) {
	var (
		l          job.JobLog
		status     string
		orgID      sql.NullString
		finishedAt sql.NullTime
	)
	if err := row.Scan(
		&l.ID, &l.JobID, &orgID, &status, &l.Note, &l.LockedBy, &l.LockedKey,
		&l.Attempt, &l.StartedAt, &finishedAt,
	); err != nil {
		return job.JobLog{}, fmt.Errorf("scan job log: %w", err)
	}
	l.Status = job.LogStatus(status)
	if orgID.Valid {
		l.OrganizationID = orgID.String
	}
	if finishedAt.Valid {
		t := finishedAt.Time
		l.FinishedAt = &t
	}
	return l, nil
}

// nowUTC is var-indirection so tests can pin time. Not exported.
var nowUTC = func() time.Time { return time.Now().UTC() }
