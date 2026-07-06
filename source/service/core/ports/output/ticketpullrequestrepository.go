package output

import (
	"context"

	"naokiagents/service/core/domain/ticket"
)

// TicketPullRequestRepository persists the pull requests opened for a ticket
// during EXECUTION publish, so later actions (manual publish/merge, code
// review) can locate them without replaying job payloads.
type TicketPullRequestRepository interface {
	// Save upserts a PR by (ticket_id, repo_full_name, pr_number). Re-saving an
	// existing PR refreshes its installation, url and state.
	Save(ctx context.Context, pr ticket.PullRequest) error
	// ListByTicketID returns the PRs for a ticket, oldest first. A ticket with
	// no PRs returns an empty slice.
	ListByTicketID(ctx context.Context, ticketID string) ([]ticket.PullRequest, error)
	// SetState updates the lifecycle state of a persisted PR.
	SetState(ctx context.Context, ticketID, repoFullName string, prNumber int, state ticket.PullRequestState) error
}
