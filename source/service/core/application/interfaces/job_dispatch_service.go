package interfaces

import (
	"context"
	"time"

	"naokiagents/service/core/domain/job"
)

// JobDispatchService enqueues jobs built from [JobEnqueueRequest] values.
// Add job kinds under library/jobenqueue/<name>/ where name is
// [job.Kind.EnqueuePackageName], not by extending this interface.
//
// Enqueue persists variadic requests sequentially. A failure on request N
// leaves requests 1..N-1 already queued; there is no rollback. Callers
// enqueueing multiple jobs (e.g. one CODE_REVIEW per PR) must tolerate
// partial success or implement their own compensation.
type JobDispatchService interface {
	Enqueue(ctx context.Context, requests ...JobEnqueueRequest) ([]job.Job, error)
}

// JobEnqueueRequest is one enqueue intent: kind, idempotency, retry budget,
// and JSON payload bytes.
type JobEnqueueRequest interface {
	Kind() job.Kind
	IdempotencyKey() string
	MaxAttempts() int
	PayloadBytes() ([]byte, error)
}

// JobEnqueueLockKey is implemented by kinds that serialize claim via lock key.
type JobEnqueueLockKey interface {
	LockKey() string
}

// JobEnqueueKeys is implemented by kinds whose job concerns tickets, projects
// or repositories: Keys lists every one of them (see [job.TicketKey]) so the
// queue can find the job by key without reading its payload.
type JobEnqueueKeys interface {
	Keys() []string
}

// JobEnqueuePriority is implemented by kinds that carry a claim priority.
// Higher values are claimed first (matches the queue's ORDER BY priority DESC).
type JobEnqueuePriority interface {
	JobPriority() int
}

// JobEnqueueClaimableDelay is implemented by kinds that defer first claim.
type JobEnqueueClaimableDelay interface {
	ClaimableDelay() time.Duration
}

// JobEnqueueOrganization is implemented by kinds that carry an explicit organization ID.
// When empty, [JobDispatchService] falls back to [input.CurrentOrganization] on the context DI scope.
type JobEnqueueOrganization interface {
	OrganizationID() string
}
