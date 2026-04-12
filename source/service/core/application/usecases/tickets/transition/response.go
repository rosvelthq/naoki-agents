package transition

import "naokiagents/service/core/domain/ticket"

type Response struct {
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
