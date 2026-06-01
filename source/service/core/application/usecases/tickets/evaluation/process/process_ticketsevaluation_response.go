package process

import (
	"naokiagents/service/core/application/interfaces"
	evallib "naokiagents/service/core/application/usecases/tickets/evaluation/library"
)

type TicketEvaluation = evallib.TicketEvaluation

type Response struct {
	interfaces.UseCaseBaseResult
	JobID    string
	Tickets  []TicketEvaluation
	RepoKeys []string
}
