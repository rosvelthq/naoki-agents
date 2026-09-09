package publish

import (
	"naokiagents/service/core/application/interfaces"
	evallib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/library"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	JobID    string
	JobLogID string
	Tickets  []evallib.TicketEvaluation
	RepoKeys []string
}
