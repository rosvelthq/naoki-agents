package output

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"naokiagents/service/core/domain/job"
)

// ErrNoJob is returned by [JobQueue.Claim] when the queue has no claimable
// rows. Workers treat it as "sleep and retry", not a failure.
var ErrNoJob = errors.New("jobqueue: no claimable job")

// ErrLeaseLost is returned by the writes that close a claim when the row is
// no longer held by that claim: a later claim took it, or it was cancelled or
// reclaimed. Nothing was written. Workers log it; it is not a job failure.
var ErrLeaseLost = errors.New("jobqueue: lease lost")

// JobQueue is the output port for the persistent unit-of-work queue. The
// implementation is expected to be transactional — callers supply a
// tx-bound context (via [TxManager]) when an enqueue must be atomic with
// the write that triggered it (plan 02: ticket-transition → evaluation).
//
// idempotency is the logical identity: only one active (QUEUED or RUNNING) row
// per key. The semantic shape of the key is the enqueuing use case's contract.
type JobQueue interface {
	// Enqueue persists a Queued job. Idempotent on j.Idempotency: if a
	// non-terminal job with the same key exists, returns that job
	// unchanged and does not insert a duplicate. Safe to call inside a
	// caller-provided tx-bound context.
	Enqueue(ctx context.Context, j job.Job) (job.Job, error)

	// Claim atomically picks the oldest highest-priority claimable row,
	// promotes it to RUNNING, inserts a RUNNING job log entry, and returns
	// both. Claims QUEUED rows where claimable_at <= now() and expires_at
	// is not exceeded. When `kinds` is non-empty the row is restricted to
	// those kinds. Empty `kinds` matches any kind. Returns [ErrNoJob] when
	// nothing is claimable. workerID is recorded for observability.
	Claim(ctx context.Context, workerID string, kinds []job.Kind) (job.Job, job.JobLog, error)

	// ClaimCapped claims like [JobQueue.Claim] for one kind, and only while
	// fewer than caps.Total jobs of that kind are RUNNING overall and fewer
	// than caps.PerOrganization in the candidate's organization. The caps
	// hold across concurrent claimers. Both caps must be positive.
	ClaimCapped(ctx context.Context, workerID string, kind job.Kind, caps job.Caps) (job.Job, job.JobLog, error)

	// Complete transitions the job held by lease to FINISHED and closes the
	// lease's log row with the log-level status and note. Writes result
	// (JSONB) on the job row. [ErrLeaseLost] when lease no longer holds it.
	Complete(ctx context.Context, lease job.Lease, logStatus job.LogStatus, note string, result json.RawMessage) error

	// Fail records a crash-class failure. Transitions RUNNING → QUEUED
	// (so the claim loop picks it back up after claimableAt) and updates
	// the RUNNING log row to FAILED. Increments attempt. If attempt >=
	// max_attempts, transitions to FINISHED instead (exhausted).
	// claimableAt is the earliest time the row should be picked up again
	// (typically now + 5min backoff).
	// [ErrLeaseLost] when lease no longer holds the job.
	Fail(ctx context.Context, lease job.Lease, crashErr string, claimableAt time.Time) error

	// Snooze parks a Running job until claimableAt due to an external
	// condition that may resolve on its own. Transitions RUNNING → QUEUED
	// and updates the RUNNING log row to SNOOZED. Does NOT consume an attempt.
	// [ErrLeaseLost] when lease no longer holds the job.
	Snooze(ctx context.Context, lease job.Lease, reason string, claimableAt time.Time) error

	// Cancel transitions any non-terminal job to FINISHED and updates the
	// corresponding RUNNING log row to CANCELLED. Running workers observe
	// the cancellation via ctx.Done() at safe points.
	Cancel(ctx context.Context, jobID string) error

	// ListByKeys returns the jobs carrying any of keys, newest first; only
	// QUEUED and RUNNING ones when activeOnly. No keys returns nothing.
	ListByKeys(ctx context.Context, keys []string, activeOnly bool) ([]job.Job, error)

	// GetByID returns the job with the given ID, or (nil, nil) when no
	// row exists.
	GetByID(ctx context.Context, jobID string) (*job.Job, error)

	// GetByIDs returns jobs keyed by ID. Missing IDs are omitted.
	// Empty slice returns an empty map.
	GetByIDs(ctx context.Context, jobIDs []string) (map[string]*job.Job, error)

	// TouchActivityBatch sets last_activity_at = now() for RUNNING jobs in ids.
	// Missing or non-RUNNING ids are skipped. Empty slice is a no-op.
	TouchActivityBatch(ctx context.Context, jobIDs []string) error
}
