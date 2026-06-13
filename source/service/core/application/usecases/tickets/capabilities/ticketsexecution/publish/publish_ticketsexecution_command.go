package publish

import (
	"naokiagents/service/core/application/interfaces"
	publishlib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/publish/library"
	"naokiagents/service/core/domain/ticketexecution"
)

// WorkspacePublishRoute is re-exported for worker handlers mapping process output.
type WorkspacePublishRoute = publishlib.WorkspacePublishRoute

type Command struct {
	interfaces.UseCaseBaseCommand
	JobID         string
	Attempt       ticketexecution.Attempt
	Outcomes      []ticketexecution.WorkspaceOutcome
	PublishRoutes []WorkspacePublishRoute
	FinalMessage  string
}
