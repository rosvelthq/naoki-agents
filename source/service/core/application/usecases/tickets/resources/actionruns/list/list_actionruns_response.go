package list

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/actionrun"
)

type RunSummary struct {
	ID            string
	ProjectID     string
	TicketID      string
	ActionKind    actionrun.ActionKind
	OccurrenceKey string
	Status        actionrun.Status
	CurrentStep   string
	JobID         string
	ErrorCode     string
	ErrorMessage  string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type Response struct {
	interfaces.UseCaseBaseResponse
	Items []RunSummary
	Total int
}
