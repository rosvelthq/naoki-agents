// Package postgres is the Postgres driver of [jobmachine.Queue], over the
// orc_jobs and orc_job_logs tables.
//
// A claim is one statement: it promotes the row, gives it a new lease and
// inserts the lease's RUNNING log together. The writes that close a claim
// are fenced by that lease. Lock-key mutual exclusion is a unique index over
// RUNNING rows (orc_jobs_one_running_per_lock_key_idx).
//
// The queue participates in the caller's transactional context: with
// [WithConn] the driver resolves its connection per call, so an enqueue
// triggered by another write shares the caller's transaction.
package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/lib/pq"

	"naokiagents/services/jobmachine"
)

var _ jobmachine.Queue = (*Queue)(nil)

// Querier is what a query runs on: the *sql.DB, or the caller's *sql.Tx.
type Querier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// Queue is the Postgres [jobmachine.Queue].
type Queue struct {
	db   *sql.DB
	conn func(context.Context) Querier
}

// Option configures [New].
type Option func(*Queue)

// WithConn resolves the Querier per call, so a caller's transaction carried
// in ctx is joined. Default: always db.
func WithConn(conn func(context.Context) Querier) Option {
	return func(q *Queue) { q.conn = conn }
}

// New returns a Queue over db. ClaimCapped always opens its own transaction
// from db, whatever WithConn resolves (see its comment).
func New(db *sql.DB, opts ...Option) *Queue {
	q := &Queue{db: db}
	q.conn = func(context.Context) Querier { return db }
	for _, opt := range opts {
		opt(q)
	}
	return q
}

// jobColumns is the canonical SELECT list for orc_jobs.
const jobColumns = `
	id, organization_id, idempotency, kind, status, payload, COALESCE(result, '{}'::jsonb), priority,
	lock_key, attempt, max_attempts,
	claimable_at, expires_at, created_at, last_activity_at, lease_id, keys`

// jobLogColumns is the canonical SELECT list for orc_job_logs.
const jobLogColumns = `
	id, job_id, organization_id, status, COALESCE(note, ''), COALESCE(locked_by, ''), COALESCE(locked_key, ''),
	attempt, started_at, finished_at`

type scanner interface {
	Scan(dest ...any) error
}

// jobRow holds the Scan targets for one row in the jobColumns order.
type jobRow struct {
	j              jobmachine.Job
	kind, status   string
	orgID, lockKey sql.NullString
	leaseID        sql.NullString
	result         []byte
	expiresAt      sql.NullTime
	lastActivityAt sql.NullTime
}

func (r *jobRow) dest() []any {
	return []any{
		&r.j.ID, &r.orgID, &r.j.Idempotency, &r.kind, &r.status, &r.j.Payload, &r.result, &r.j.Priority,
		&r.lockKey, &r.j.Attempt, &r.j.MaxAttempts,
		&r.j.ClaimableAt, &r.expiresAt, &r.j.CreatedAt, &r.lastActivityAt, &r.leaseID, pq.Array(&r.j.Keys),
	}
}

func (r *jobRow) job() jobmachine.Job {
	j := r.j
	j.Kind = jobmachine.Kind(r.kind)
	j.Status = jobmachine.Status(r.status)
	j.Result = r.result
	j.OrganizationID = r.orgID.String
	j.LockKey = r.lockKey.String
	j.LeaseID = r.leaseID.String
	if r.expiresAt.Valid {
		t := r.expiresAt.Time
		j.ExpiresAt = &t
	}
	if r.lastActivityAt.Valid {
		t := r.lastActivityAt.Time
		j.LastActivityAt = &t
	}
	return j
}

// jobLogRow holds the Scan targets for one row in the jobLogColumns order.
type jobLogRow struct {
	l          jobmachine.JobLog
	status     string
	orgID      sql.NullString
	finishedAt sql.NullTime
}

func (r *jobLogRow) dest() []any {
	return []any{
		&r.l.ID, &r.l.JobID, &r.orgID, &r.status, &r.l.Note, &r.l.LockedBy, &r.l.LockedKey,
		&r.l.Attempt, &r.l.StartedAt, &r.finishedAt,
	}
}

func (r *jobLogRow) log() jobmachine.JobLog {
	l := r.l
	l.Status = jobmachine.LogStatus(r.status)
	l.OrganizationID = r.orgID.String
	if r.finishedAt.Valid {
		t := r.finishedAt.Time
		l.FinishedAt = &t
	}
	return l
}

// scanJob reads one row in the jobColumns order.
func scanJob(row scanner) (jobmachine.Job, error) {
	var r jobRow
	if err := row.Scan(r.dest()...); err != nil {
		return jobmachine.Job{}, fmt.Errorf("scan job: %w", err)
	}
	return r.job(), nil
}

// scanJobLog reads one row in the jobLogColumns order.
func scanJobLog(row scanner) (jobmachine.JobLog, error) {
	var r jobLogRow
	if err := row.Scan(r.dest()...); err != nil {
		return jobmachine.JobLog{}, fmt.Errorf("scan job log: %w", err)
	}
	return r.log(), nil
}

// leaseArg is the lease id as a query argument: NULL for a row claimed
// before leases existed.
func leaseArg(lease jobmachine.Lease) any {
	if lease.ID == "" {
		return nil
	}
	return lease.ID
}

// nowUTC is var-indirection so tests can pin time. Not exported.
var nowUTC = func() time.Time { return time.Now().UTC() }
