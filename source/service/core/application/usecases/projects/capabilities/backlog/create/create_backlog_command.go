package create

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/backlog"
)

type Clarification struct {
	Question string
	Answer   string
}

// Command carries the inputs to create a project from a generated backlog.
type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID      string
	OrganizationID string
	Name           string
	Description    string
	Backlog        backlog.Backlog
	Clarifications []Clarification
}
