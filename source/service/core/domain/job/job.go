// Package job is the domain for the unit-of-work queue. Jobs are created
// as a side-effect of business events (plan 02: ticket transitions into
// TODO enqueues a TicketEvaluationJob) and consumed by workers
// (plan 03+). The domain has no knowledge of environments, LLMs, HTTP, or
// persistence — it exists solely to describe the lifecycle of one piece
// of asynchronous work.
//
// A job is not inherently ticket- or project-scoped: see flows.en.md for
// the full job catalog — code-review jobs are PR-scoped, sync-class jobs
// carry no ticket at all. Per-kind data (e.g. TicketEvaluationJob's
// `tickets: UUID[]` command, the review PR URL, etc.) lives in the
// opaque Payload. The enqueuing use case for each kind owns that schema.
package job

import (
	"errors"
	"time"
)

// DefaultMaxAttempts is the retry budget for a freshly-enqueued job.
const DefaultMaxAttempts = 3

// Job is the persistent record of one unit of asynchronous work.
// Payload is opaque JSON — only the use case that enqueues a given kind
// defines its schema, so the port stays generic across every job kind
// listed in flows.en.md.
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
	// rows. Two RUNNING jobs can never share a non-empty LockKey — the
	// Claim SQL filters collisions. Use it to serialize work against a
	// shared resource ("project:<id>", "ticket:<id>", "pr:<n>", etc.).
	// Empty = no serialization (other rows are free to run in parallel).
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
	// Keys are the handles the enqueuer declared for the job (see
	// [TicketKey]); the queue finds jobs by them and never reads Payload.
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

// JobLog is one operational entry in the append-only orc_job_logs table.
// Every claim creates a RUNNING log; every resolution updates it.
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

// New validates required fields and returns a Queued job ready to be
// handed to [output.JobQueue.Enqueue]. The caller is responsible for
// constructing a payload that matches the kind's schema and for choosing
// an idempotency key — the domain only enforces that both are present.
func New(kind Kind, payload []byte, idempotency string) (*Job, error) {
	if idempotency == "" {
		return nil, errors.New("idempotency is required")
	}
	if len(payload) == 0 {
		payload = []byte("{}")
	}
	return &Job{
		Kind:        kind,
		Payload:     payload,
		Idempotency: idempotency,
		Status:      StatusQueued,
		Attempt:     1,
		MaxAttempts: DefaultMaxAttempts,
		ClaimableAt: time.Now(),
		CreatedAt:   time.Now(),
	}, nil
}
