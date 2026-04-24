// Package postgresql is the Postgres adapter for the [output.JobQueue] port.
//
// It piggybacks on the existing `jobs` table (see
// supabase/migrations/20260418093344_create_jobs_table.sql) so the queue participates in
// the service's single transactional context: an enqueue triggered by a
// ticket transition shares the caller's tx via [postgresql.Client.Conn].
//
// Claim uses SELECT ... FOR UPDATE SKIP LOCKED so multiple workers can
// poll concurrently without starving each other.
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

// jobColumns is the canonical SELECT list. Every read returns the same
// row shape so scan helpers can be shared. The legacy ticket_id /
// project_id columns on the table are intentionally NOT in this list —
// the domain is kind-agnostic, per-kind references live in `payload`.
const jobColumns = `
	id, kind, status, payload, idempotency_key, lock_key,
	attempt, max_attempts, COALESCE(note, ''), created_at, started_at, completed_at`

// scanJob reads one row in the jobColumns order. Using a named helper
// keeps the five or so SQL call sites in sync when columns change.
func scanJob(row interface {
	Scan(dest ...any) error
}) (job.Job, error) {
	var (
		j          job.Job
		kind       string
		status     string
		idemKey    sql.NullString
		lockKey    sql.NullString
		startedAt  sql.NullTime
		finishedAt sql.NullTime
	)
	if err := row.Scan(
		&j.ID, &kind, &status, &j.Payload, &idemKey, &lockKey,
		&j.Attempt, &j.MaxAttempts, &j.Note, &j.CreatedAt, &startedAt, &finishedAt,
	); err != nil {
		return job.Job{}, fmt.Errorf("scan job: %w", err)
	}
	j.Kind = job.Kind(kind)
	j.Status = job.Status(status)
	if idemKey.Valid {
		j.IdempotencyKey = idemKey.String
	}
	if lockKey.Valid {
		j.LockKey = lockKey.String
	}
	if startedAt.Valid {
		t := startedAt.Time
		j.StartedAt = &t
	}
	if finishedAt.Valid {
		t := finishedAt.Time
		j.FinishedAt = &t
	}
	return j, nil
}

// nowUTC is var-indirection so tests can pin time. Not exported.
var nowUTC = func() time.Time { return time.Now().UTC() }
