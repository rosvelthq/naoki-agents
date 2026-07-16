package create

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/ticket"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	ID          string
	Name        string
	Description string
	Status      string
	Substatus   string
	Agentic     *ticket.Agentic
	Priority    int
	Confidence  *int
	Effort      *ticket.Effort
	// Kind is the created ticket's kind ("STANDARD" or "INTERACTIVE").
	Kind string
	// ChatThreadID and WorklogThreadID are set only for INTERACTIVE session
	// tickets; they are empty for standard tickets.
	ChatThreadID    string
	WorklogThreadID string
}
