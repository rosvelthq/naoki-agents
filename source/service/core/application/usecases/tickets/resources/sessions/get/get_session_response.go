package get

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	sessionlib "naokiagents/service/core/application/usecases/tickets/resources/sessions/library"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	ID                string
	ProjectID         string
	Name              string
	Description       string
	Status            string
	Substatus         string
	ChatThreadID      string
	TurnCount         int
	SendInProgress    bool
	AssignedMemberIDs []string
	ForkedFrom        *sessionlib.ForkInfo
	CreatedAt         time.Time
	UpdatedAt         time.Time
}
