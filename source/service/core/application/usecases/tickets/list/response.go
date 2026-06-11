package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/ticket"
)

type TicketSummary struct {
	ID              string
	Name            string
	Status          string
	Substatus       string
	Agentic         *ticket.Agentic
	Priority        int
	Confidence      *int
	Complexity      *ticket.ComplexityTier
	AssignedAgentID *string
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Items []TicketSummary
	Total int
}
