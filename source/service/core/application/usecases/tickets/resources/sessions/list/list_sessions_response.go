package list

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	sessionlib "naokiagents/service/core/application/usecases/tickets/resources/sessions/library"
)

type SessionSummary struct {
	ID                string
	Name              string
	Status            string
	Substatus         string
	TurnCount         int
	AssignedMemberIDs []string
	ForkedFrom        *sessionlib.ForkInfo
	UpdatedAt         time.Time
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Items []SessionSummary
	Total int
}
