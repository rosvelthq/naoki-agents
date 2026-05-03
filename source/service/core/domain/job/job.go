// Package job is the domain for the unit-of-work queue. Jobs are created
// as a side-effect of business events (plan 02: ticket transitions into
// TODO enqueues a TicketEvaluationJob) and consumed by workers
// (plan 03+). The domain has no knowledge of containers, LLMs, HTTP, or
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

// DefaultMaxAttempts is the retry budget for a freshly-enqueued job. A
// crash-class failure (flows.en.md § Failure & Cancellation) consumes one
// attempt and re-enqueues; at Attempt == MaxAttempts the job transitions
// terminally to Failed.
const DefaultMaxAttempts = 3

// Job is the persistent record of one unit of asynchronous work.
// Payload is opaque JSON — only the use case that enqueues a given kind
// defines its schema, so the port stays generic across every job kind
// listed in flows.en.md.
type Job struct {
	ID             string
	Kind           Kind
	Status         Status
	Payload        []byte
	IdempotencyKey string
	// LockKey is the mutual-exclusion key the queue honors when claiming
	// rows. Two RUNNING jobs can never share a non-empty LockKey — the
	// Claim SQL filters collisions. Use it to serialize work against a
	// shared resource ("project:<id>", "ticket:<id>", "pr:<n>", etc.).
	// Empty = no serialization (other rows are free to run in parallel).
	LockKey     string
	Attempt     int
	MaxAttempts int
	// Note is the free-text terminal annotation persisted on the queue
	// row. On Failed rows it is the crash/tool error. On Succeeded rows
	// it is informational (e.g. a non-fatal publish-step failure that
	// did not block the job from succeeding). Empty on non-terminal rows.
	Note       string
	CreatedAt  time.Time
	StartedAt  *time.Time
	FinishedAt *time.Time
}

// Redriveable reports whether j can be manually or automatically redriven.
// Only terminal FAILED rows with a recorded completion time are eligible.
// UNWORKABLE rows return false — the caller must use Force to override.
func Redriveable(j Job) bool {
	return j.Status == StatusFailed && j.FinishedAt != nil
}

// New validates required fields and returns a Queued job ready to be
// handed to [output.JobQueue.Enqueue]. The caller is responsible for
// constructing a payload that matches the kind's schema and for choosing
// an idempotency key — the domain only enforces that both are present.
func New(kind Kind, payload []byte, idempotencyKey string) (*Job, error) {
	if !kind.IsValid() {
		return nil, errors.New("invalid job kind")
	}
	if idempotencyKey == "" {
		return nil, errors.New("idempotencyKey is required")
	}
	if len(payload) == 0 {
		payload = []byte("{}")
	}
	return &Job{
		Kind:           kind,
		Payload:        payload,
		IdempotencyKey: idempotencyKey,
		Status:         StatusQueued,
		Attempt:        0,
		MaxAttempts:    DefaultMaxAttempts,
		CreatedAt:      time.Now(),
	}, nil
}
