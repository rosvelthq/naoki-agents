package publish

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/ticketexecution"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	JobID         string
	Attempt       ticketexecution.Attempt
	Outcomes      []ticketexecution.WorkspaceOutcome
	PublishRoutes []WorkspacePublishRoute
	FinalMessage  string
}
