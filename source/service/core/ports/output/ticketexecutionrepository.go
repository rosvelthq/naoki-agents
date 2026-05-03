package output

import (
	"context"
	"time"

	"naokiagents/service/core/domain/ticketexecution"
)

// TicketExecutionRepository persists the per-attempt log of the
// EXECUTION worker. The attempt row carries loop-level fields; per-repo
// outputs (branch, SHAs, diff, PR) live in the child
// `ticket_execution_workspaces` table, addressed via the same port.
type TicketExecutionRepository interface {
	// Create inserts one execution row in StatusRunning, returning the
	// assigned UUID.
	Create(ctx context.Context, a ticketexecution.Attempt) (string, error)

	// Update writes a terminal status (and counters / completed_at)
	// onto an existing row. The row is matched by ID.
	Update(ctx context.Context, a ticketexecution.Attempt) error

	// GetLatestForTicket returns the most recent execution Attempt for
	// the given ticket, or nil if none exists.
	GetLatestForTicket(ctx context.Context, ticketID string) (*ticketexecution.Attempt, error)

	// ListRunningStartedBefore returns RUNNING attempts whose StartedAt
	// is older than cutoff. The execution reaper uses this to flip
	// stale rows to Aborted when the worker crashed mid-run.
	ListRunningStartedBefore(ctx context.Context, cutoff time.Time) ([]ticketexecution.Attempt, error)

	// InsertWorkspaceOutcome appends one row to
	// `ticket_execution_workspaces`. Uniqueness is on
	// (ticket_execution_id, repository_id).
	InsertWorkspaceOutcome(ctx context.Context, o ticketexecution.WorkspaceOutcome) (string, error)

	// UpdateWorkspaceOutcomePR sets pr_number on an outcome row
	// matched by ID. Used by publish after the per-repo PR opens.
	UpdateWorkspaceOutcomePR(ctx context.Context, outcomeID string, prNumber int) error

	// ListWorkspaceOutcomes returns every outcome row attached to the
	// given attempt, in insertion order.
	ListWorkspaceOutcomes(ctx context.Context, attemptID string) ([]ticketexecution.WorkspaceOutcome, error)
}
