package interfaces

import (
	"context"
	"time"
)

// ImageBuildReadyOpts tunes repo-image readiness checks for worker IsHandleable.
type ImageBuildReadyOpts struct {
	// PendingSnooze is returned when image builds are not ready yet (minor block).
	PendingSnooze time.Duration
}

// BlockerReadyOpts tunes BLOCKED_BY readiness checks for worker IsHandleable.
type BlockerReadyOpts struct {
	// PendingSnooze is returned when open blockers remain (minor block).
	PendingSnooze time.Duration
}

// JobReadinessService checks whether a queued job's ticket can run (shared worker gates).
type JobReadinessService interface {
	// ForTicketImageBuilds verifies every repo linked to the ticket's project has a
	// succeeded repo_image_build. Returns WorkerReadyResult with Pass=false when blocked.
	ForTicketImageBuilds(ctx context.Context, ticketID string, opts ImageBuildReadyOpts) (WorkerReadyResult, error)
	// ForTicketOpenBlockers snoozes execution while BLOCKED_BY peers are not DONE.
	ForTicketOpenBlockers(ctx context.Context, ticketID string, opts BlockerReadyOpts) (WorkerReadyResult, error)
}
