package process

import (
	"naokiagents/service/core/application/interfaces"
	proclib "naokiagents/service/core/application/usecases/tickets/evaluation/process/library"
)

type TicketEvaluation = proclib.TicketEvaluation

type Response struct {
	interfaces.UseCaseBaseResult
	JobID    string
	Tickets  []TicketEvaluation
	RepoKeys []string
}
