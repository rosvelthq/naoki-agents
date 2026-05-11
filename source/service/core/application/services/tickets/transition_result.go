package tickets

import "naokiagents/service/core/domain/ticket"

// TransitionResult carries the ticket state after a successful transition,
// including any cascading events that were triggered.
type TransitionResult struct {
	ID              string
	Name            string
	Description     string
	Status          string
	Priority        int
	Confidence      *int
	Complexity      *ticket.ComplexityTier
	BlockedEvents   []ticket.TicketBlocked
	UnblockedEvents []ticket.TicketUnblocked
}
