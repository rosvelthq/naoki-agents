// Package jobmachine is a persistent queue of units of work: enqueue, claim
// under a lease, close the claim, find by keys. It knows nothing about what a
// job means.
//
// This root package is the public contract; the drivers live in sibling
// packages (postgres, memory) and pass the same suite (conformance). The
// integrator defines its own kinds, payloads and keys: the queue never reads
// a payload, never joins another table, and finds jobs only by the keys the
// enqueuer declared. Caps are counted per OrganizationID, and a claim is
// identified by its [Lease], so a worker that lost its claim cannot close the
// next attempt.
//
// Mutual exclusion is the queue's: two RUNNING jobs never share a non-empty
// LockKey. An enqueue can be atomic with the caller's own write: the Postgres
// driver resolves its connection per call (postgres.WithConn), so a
// transaction carried in the context is joined.
package jobmachine

import (
	"context"
	"encoding/json"
	"time"
)

// DefaultMaxAttempts is the retry budget for a freshly-enqueued job.
const DefaultMaxAttempts = 3

// Kind identifies the activity a job represents. The set is open: the
// integrator defines its kinds, the queue treats them as opaque strings.
type Kind string

// Status is the lifecycle state of a job.
// State machine (3 states):
//
//	QUEUED → RUNNING → FINISHED
//	RUNNING → QUEUED (snooze or fail-with-retry)
//
// Terminal: FINISHED.
type Status string

const (
	StatusQueued   Status = "QUEUED"
	StatusRunning  Status = "RUNNING"
	StatusFinished Status = "FINISHED"
)

// IsTerminal reports whether s is FINISHED.
func (s Status) IsTerminal() bool {
	return s == StatusFinished
}

// LogStatus is the operational detail of one claim's log entry. Every claim
// writes a RUNNING log row; every resolution updates it.
type LogStatus string

const (
	LogStatusRunning    LogStatus = "RUNNING"
	LogStatusSnoozed    LogStatus = "SNOOZED"
	LogStatusSucceeded  LogStatus = "SUCCEEDED"
	LogStatusFailed     LogStatus = "FAILED"
	LogStatusUnworkable LogStatus = "UNWORKABLE"
	LogStatusExpired    LogStatus = "EXPIRED"
	LogStatusCancelled  LogStatus = "CANCELLED"
)

// Job is the persistent record of one unit of asynchronous work.
// Payload is opaque JSON: only the code that enqueues a given kind defines
// its schema.
type Job struct {
	ID             string
	OrganizationID string
	Idempotency    string
	Kind           Kind
	Status         Status
	Payload        []byte
	Result         []byte
	// Priority orders claim candidates (higher = sooner). Default 0.
	Priority int
	// LockKey is the mutual-exclusion key the queue honors when claiming
	// rows. Two RUNNING jobs can never share a non-empty LockKey. Use it to
	// serialize work against a shared resource. Empty = no serialization
	// (other rows are free to run in parallel).
	LockKey     string
	Attempt     int
	MaxAttempts int
	ClaimableAt time.Time
	ExpiresAt   *time.Time
	CreatedAt   time.Time
	// LastActivityAt is the last worker liveness signal while RUNNING.
	LastActivityAt *time.Time
	// LeaseID identifies the claim that currently holds (or last held) the
	// row. It equals the id of that claim's RUNNING [JobLog].
	LeaseID string
	// Keys are the handles the enqueuer declared for the job; the queue finds
	// jobs by them ([Queue.ListByKeys]) and never reads Payload.
	Keys []string
}

// Lease is one claim of a job. Writes that close a claim (complete, fail,
// snooze) carry it, and the queue refuses them once another claim or a
// cancel has taken the row: a worker that lost its claim cannot close the
// next attempt. ID is the claim's [JobLog] id; empty only for rows claimed
// before leases existed.
type Lease struct {
	JobID string
	ID    string
}

// Caps bounds how many jobs of one kind run at once, in total and per
// organization. Both must be positive.
type Caps struct {
	Total           int
	PerOrganization int
}

// JobLog is one operational entry of the append-only claim log. Every claim
// creates a RUNNING log; every resolution updates it.
type JobLog struct {
	ID             string
	JobID          string
	OrganizationID string
	Status         LogStatus
	Note           string
	LockedBy       string
	LockedKey      string
	Attempt        int
	StartedAt      time.Time
	FinishedAt     *time.Time
}

// Lease is the claim this log entry records.
func (l JobLog) Lease() Lease { return Lease{JobID: l.JobID, ID: l.ID} }

// Queue is the persistent unit-of-work queue. Implementations are expected to
// be transactional: callers that need an enqueue to be atomic with their own
// write supply a transaction-bound context (the driver says how).
//
// idempotency is the logical identity: only one active (QUEUED or RUNNING) row
// per key. The semantic shape of the key is the enqueuer's contract.
type Queue interface {
	// Enqueue persists a Queued job. Idempotent on j.Idempotency: if a
	// non-terminal job with the same key exists, returns that job
	// unchanged and does not insert a duplicate. Safe to call inside a
	// caller-provided tx-bound context.
	Enqueue(ctx context.Context, j Job) (Job, error)

	// Claim atomically picks the oldest highest-priority claimable row,
	// promotes it to RUNNING, inserts a RUNNING job log entry, and returns
	// both. Claims QUEUED rows where claimable_at <= now() and expires_at
	// is not exceeded. When `kinds` is non-empty the row is restricted to
	// those kinds. Empty `kinds` matches any kind. Returns [ErrNoJob] when
	// nothing is claimable. workerID is recorded for observability.
	Claim(ctx context.Context, workerID string, kinds []Kind) (Job, JobLog, error)

	// ClaimCapped claims like [Queue.Claim] for one kind, and only while
	// fewer than caps.Total jobs of that kind are RUNNING overall and fewer
	// than caps.PerOrganization in the candidate's organization. The caps
	// hold across concurrent claimers. Both caps must be positive.
	ClaimCapped(ctx context.Context, workerID string, kind Kind, caps Caps) (Job, JobLog, error)

	// Complete transitions the job held by lease to FINISHED and closes the
	// lease's log row with the log-level status and note. Writes result
	// (JSONB) on the job row. [ErrLeaseLost] when lease no longer holds it.
	Complete(ctx context.Context, lease Lease, logStatus LogStatus, note string, result json.RawMessage) error

	// Fail records a crash-class failure. Transitions RUNNING → QUEUED
	// (so the claim loop picks it back up after claimableAt) and updates
	// the RUNNING log row to FAILED. Increments attempt. If attempt >=
	// max_attempts, transitions to FINISHED instead (exhausted).
	// claimableAt is the earliest time the row should be picked up again
	// (typically now + 5min backoff).
	// [ErrLeaseLost] when lease no longer holds the job.
	Fail(ctx context.Context, lease Lease, crashErr string, claimableAt time.Time) error

	// Snooze parks a Running job until claimableAt due to an external
	// condition that may resolve on its own. Transitions RUNNING → QUEUED
	// and updates the RUNNING log row to SNOOZED. Does NOT consume an attempt.
	// [ErrLeaseLost] when lease no longer holds the job.
	Snooze(ctx context.Context, lease Lease, reason string, claimableAt time.Time) error

	// Cancel transitions any non-terminal job to FINISHED and updates the
	// corresponding RUNNING log row to CANCELLED. Running workers observe
	// the cancellation via ctx.Done() at safe points.
	Cancel(ctx context.Context, jobID string) error

	// ListByKeys returns the jobs carrying any of keys, newest first; only
	// QUEUED and RUNNING ones when activeOnly. No keys returns nothing.
	ListByKeys(ctx context.Context, keys []string, activeOnly bool) ([]Job, error)

	// GetByID returns the job with the given ID, or (nil, nil) when no
	// row exists.
	GetByID(ctx context.Context, jobID string) (*Job, error)

	// GetByIDs returns jobs keyed by ID. Missing IDs are omitted.
	// Empty slice returns an empty map.
	GetByIDs(ctx context.Context, jobIDs []string) (map[string]*Job, error)

	// TouchActivityBatch sets last_activity_at = now() for RUNNING jobs in ids.
	// Missing or non-RUNNING ids are skipped. Empty slice is a no-op.
	TouchActivityBatch(ctx context.Context, jobIDs []string) error

	// ReclaimStaleRunning requeues RUNNING jobs whose last activity is older
	// than staleBefore (typically after a process panic): each one is failed
	// under the lease it was read with, with note, so a job whose worker
	// closes it meanwhile is left alone. Returns the reclaimed jobs for
	// callers that need kind-specific cleanup.
	ReclaimStaleRunning(ctx context.Context, staleBefore time.Time, note string) ([]Job, error)
}
