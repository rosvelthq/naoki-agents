package get

import (
	"naokiagents/service/core/application/interfaces"
	"time"

	"naokiagents/service/core/domain/ticket"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	ID                string
	Name              string
	Description       string
	Kind              string
	Status            string
	Substatus         string
	Agentic           *ticket.Agentic
	Priority          int
	Confidence        *int
	Effort            *ticket.Effort
	AssignedAgentID   *string
	AssignedMemberIDs []string
	DueDate           *time.Time
	ActiveValueTarget string
	ActiveRunMode     string
	Origin            *ticket.Origin
	CreatedAt         time.Time
	UpdatedAt         time.Time
}
