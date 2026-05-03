package output

import (
	"context"
	"errors"

	"naokiagents/service/core/domain/job"
)

// ErrNoJob is returned by [JobQueue.Claim] when the queue has no claimable
// rows. Workers treat it as "sleep and retry", not a failure.
var ErrNoJob = errors.New("jobqueue: no claimable job")

// JobQueue is the output port for the persistent unit-of-work queue. The
// implementation is expected to be transactional — callers supply a
// tx-bound context (via [TxManager]) when an enqueue must be atomic with
// the write that triggered it (plan 02: ticket-transition → evaluation).
//
// Idempotency keys are opaque strings owned by the enqueuing use case
// for each job kind. The queue only guarantees that two non-terminal
// rows cannot share a key; the semantic shape — which fields of the
// command go into the key and how — is the use case's contract, not
// this port's. Once a job reaches a terminal status the key is released,
// so the same trigger can enqueue a new job later (e.g. a ticket
// re-entering TODO can be re-evaluated).
type JobQueue interface {
	// Enqueue persists a Queued job. Idempotent on j.IdempotencyKey: if a
	// non-terminal job with the same key exists, returns that job
	// unchanged and does not insert a duplicate. Safe to call inside a
	// caller-provided tx-bound context.
	Enqueue(ctx context.Context, j job.Job) (job.Job, error)

	// Claim atomically moves the oldest highest-priority Queued row to
	// Running and returns it. When `kinds` is non-empty the row is
	// restricted to those kinds — that's how the EVALUATION worker
	// avoids claiming an EXECUTION job that another worker should
	// handle. Empty `kinds` matches any kind. Returns [ErrNoJob] when
	// nothing is claimable — workers back off and retry rather than
	// treating it as an error. workerID is recorded for observability;
	// the queue does not use it for authorization.
	Claim(ctx context.Context, workerID string, kinds []job.Kind) (job.Job, error)

	// Complete transitions a Running job to a terminal status and records
	// a free-text note. On Failed rows the note is the error; on
	// Succeeded rows it is informational (e.g. a non-fatal secondary
	// step failure). Idempotent on an already-terminal job — callers can
	// safely retry the RPC on timeout. Sandbox / workspace cleanup is
	// the caller's responsibility.
	Complete(ctx context.Context, jobID string, status job.Status, note string) error

	// Fail records a crash-class failure on a Running job. If the job has
	// retry budget remaining (Attempt+1 < MaxAttempts) the row is
	// re-enqueued with attempt incremented; otherwise it transitions
	// terminally to Failed. Crash-vs-tool-error classification is the
	// caller's responsibility — see plan 02 / Q5.
	Fail(ctx context.Context, jobID string, crashErr string) error

	// Cancel transitions any non-terminal job to Cancelled. Running
	// workers observe the cancellation via ctx.Done() at safe points —
	// the queue itself does not interrupt in-flight work. Idempotent on
	// already-terminal jobs (no error).
	Cancel(ctx context.Context, jobID string) error

	// ListByTicketID returns every job whose payload references ticketID,
	// newest first. The implementation filters on the payload's
	// "tickets" JSON array. Callers use this for the per-ticket read
	// endpoint (plan 04 § Step 5) — not for work dispatch. A ticket with
	// no matching jobs returns an empty slice, not an error.
	ListByTicketID(ctx context.Context, ticketID string) ([]job.Job, error)

	// GetByID returns the job with the given ID, or (nil, nil) when no
	// row exists. Used by the redrive use case to validate state before
	// requeuing.
	GetByID(ctx context.Context, jobID string) (*job.Job, error)

	// Redrive requeues a terminal FAILED row. It atomically transitions
	// the row back to QUEUED, clears the lock columns, nulls retry_after,
	// and appends a note. When resetAttempt is true the attempt counter
	// is reset to 0 so the job gets a full fresh retry budget.
	// When incrementRetryCount is true the retry_count column is
	// incremented — the auto-redriver passes true; manual callers pass
	// false. Returns [ErrNoJob] when no FAILED row with that ID exists.
	Redrive(ctx context.Context, jobID string, resetAttempt bool, incrementRetryCount bool) error

	// ListRedriveable returns up to limit job IDs that are eligible for
	// auto-retry: status = FAILED, retry_after <= now(), retry_count <
	// retry_max. Rows are claimed with FOR UPDATE SKIP LOCKED so multiple
	// redriver instances never double-process. Returns an empty slice —
	// not an error — when nothing is eligible.
	ListRedriveable(ctx context.Context, limit int) ([]string, error)
}
