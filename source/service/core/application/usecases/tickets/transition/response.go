package transition

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/ticket"
)

type Response struct {
	interfaces.UseCaseBaseResult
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
