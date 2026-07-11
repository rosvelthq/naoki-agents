package get

import (
	"time"

	"naokiagents/service/core/application/interfaces"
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
	WorklogThreadID   string
	TurnCount         int
	SendInProgress    bool
	AssignedMemberIDs []string
	CreatedAt         time.Time
	UpdatedAt         time.Time
}
