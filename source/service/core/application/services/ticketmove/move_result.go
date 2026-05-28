package ticketmove

import "naokiagents/service/core/domain/ticket"

// MoveResult is ticket state after a successful org-scoped move.
type MoveResult struct {
	ID              string
	Name            string
	Description     string
	Status          string
	Substatus       string
	Agentic         *ticket.Agentic
	Priority        int
	Confidence      *int
	Complexity      *ticket.ComplexityTier
	BlockedEvents   []ticket.TicketBlocked
	UnblockedEvents []ticket.TicketUnblocked
}
