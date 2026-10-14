package list

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	sessionlib "naokiagents/service/core/application/usecases/tickets/resources/sessions/library"
	"naokiagents/service/core/domain/ticket"
)

type SessionSummary struct {
	ID                string
	Name              string
	Status            string
	Substatus         string
	TurnCount         int
	AssignedMemberIDs []string
	ForkedFrom        *sessionlib.ForkInfo
	Origin            *ticket.Origin
	UpdatedAt         time.Time
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Items []SessionSummary
	Total int
}
