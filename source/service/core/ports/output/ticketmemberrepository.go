package output

import (
	"context"

	"naokiagents/service/core/domain/ticket"
)

// TicketMemberRepository persists the people (accounts) assigned to a ticket.
// Distinct from TicketAgentRepository: a ticket may have many member
// assignees and members never gate or trigger job execution.
type TicketMemberRepository interface {
	// ListByTicketID returns the assignments for a ticket, oldest first.
	// A ticket with no members returns an empty slice.
	ListByTicketID(ctx context.Context, ticketID string) ([]ticket.TicketMember, error)
	// ListAccountIDsByTicketID returns just the assigned account IDs, oldest
	// first. Convenience for read paths that hydrate Ticket.AssignedMemberIDs.
	ListAccountIDsByTicketID(ctx context.Context, ticketID string) ([]string, error)
	// Add assigns accountID to ticketID. Idempotent: assigning an account
	// that is already assigned is a no-op.
	Add(ctx context.Context, ticketID, accountID string) error
	// Remove unassigns accountID from ticketID. Removing an account that is
	// not assigned is a no-op.
	Remove(ctx context.Context, ticketID, accountID string) error
}
