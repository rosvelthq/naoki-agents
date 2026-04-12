package list

import "naokiagents/service/core/domain/ticket"

type TicketSummary struct {
	ID          string
	Name        string
	Status      string
	Priority    int
	Confidence  *int
	Complexity  *ticket.ComplexityTier
}

type Response struct {
	Items []TicketSummary
	Total int
}
