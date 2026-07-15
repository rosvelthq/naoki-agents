package upsert

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	TicketID     string
	RepositoryID string
	Name         string
	ValueTarget  string
	Value        string
	Sensitive    bool
}
