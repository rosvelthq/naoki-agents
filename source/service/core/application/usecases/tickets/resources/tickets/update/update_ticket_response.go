package update

import (
	"time"

	"naokiagents/service/core/application/interfaces"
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
	Effort          *ticket.Effort
	AssignedAgentID *string
	DueDate         *time.Time
}
