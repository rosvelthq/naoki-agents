package apply

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/ticketexecution"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	JobID        string
	Attempt      ticketexecution.Attempt
	Outcomes     []ticketexecution.WorkspaceOutcome
	FinalMessage string
}
