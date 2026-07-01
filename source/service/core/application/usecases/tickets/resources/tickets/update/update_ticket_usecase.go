package update

import (
	"naokiagents/service/core/application/interfaces"

	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	trackers     output.TicketTrackerRepository
	tickets      output.TicketRepository
	ticketAgents output.TicketAgentRepository
	orgAgents    output.OrgAgentRepository
	ticketMove   ticketmove.TicketMoveService
	txMgr        output.TxManager
	jobs         output.JobQueue
}

func NewUseCase(
	trackers output.TicketTrackerRepository,
	tickets output.TicketRepository,
	ticketAgents output.TicketAgentRepository,
	orgAgents output.OrgAgentRepository,
	ticketMove ticketmove.TicketMoveService,
	txMgr output.TxManager,
	jobs output.JobQueue,
) *UseCase {
	return &UseCase{
		trackers: trackers, tickets: tickets, ticketAgents: ticketAgents,
		orgAgents: orgAgents, ticketMove: ticketMove, txMgr: txMgr, jobs: jobs,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
