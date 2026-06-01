package get

import (
	"naokiagents/service/core/application/interfaces"
	"time"

	"naokiagents/service/core/domain/ticket"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	ID              string
	Name            string
	Description     string
	Status          string
	Substatus       string
	Agentic         *ticket.Agentic
	Priority        int
	Confidence      *int
	Complexity      *ticket.ComplexityTier
	AssignedAgentID *string
	DueDate         *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}
