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

// ExecutionJobClaimer is an optional extension for TICKETS_EXECUTION workers
// that enforce per-organization and instance-wide RUNNING caps at claim time.
type ExecutionJobClaimer interface {
	ClaimExecution(ctx context.Context, workerID string, perOrgCap, totalCap int) (job.Job, job.JobLog, error)
}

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

	// Complete transitions a Running job to FINISHED and updates the
	// corresponding RUNNING log row with the log-level status and note.
	// Writes result (JSONB) on the job row.
	Complete(ctx context.Context, jobID string, logStatus job.LogStatus, note string, result json.RawMessage) error

	// Fail records a crash-class failure. Transitions RUNNING → QUEUED
	// (so the claim loop picks it back up after claimableAt) and updates
	// the RUNNING log row to FAILED. Increments attempt. If attempt >=
	// max_attempts, transitions to FINISHED instead (exhausted).
	// claimableAt is the earliest time the row should be picked up again
	// (typically now + 5min backoff).
	Fail(ctx context.Context, jobID string, crashErr string, claimableAt time.Time) error

	// Snooze parks a Running job until claimableAt due to an external
	// condition that may resolve on its own. Transitions RUNNING → QUEUED
	// and updates the RUNNING log row to SNOOZED. Does NOT consume an attempt.
	Snooze(ctx context.Context, jobID string, reason string, claimableAt time.Time) error

	// Cancel transitions any non-terminal job to FINISHED and updates the
	// corresponding RUNNING log row to CANCELLED. Running workers observe
	// the cancellation via ctx.Done() at safe points.
	Cancel(ctx context.Context, jobID string) error

	// ListByTicketID returns every job whose payload references ticketID,
	// newest first. A ticket with no matching jobs returns an empty slice.
	ListByTicketID(ctx context.Context, ticketID string) ([]job.Job, error)

	// ListActiveByProjectID returns the QUEUED or RUNNING jobs tied to a
	// project, newest first. REPOSITORY_INITIALIZATION jobs carry the
	// project_id directly; NAOKIFILE_EVALUATION jobs are matched through the
	// project's repository links (payload repository_id). A project with no
	// in-flight jobs returns an empty slice. Used to rehydrate the project
	// job panel after a page reload so a still-running job is not lost.
	ListActiveByProjectID(ctx context.Context, projectID string) ([]job.Job, error)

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
