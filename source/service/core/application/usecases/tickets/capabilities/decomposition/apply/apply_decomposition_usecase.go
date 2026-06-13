package apply

import (
	"naokiagents/service/core/application/interfaces"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/ports/output"
)

// Config tunes the use case.
type Config struct{}

// UseCase persists decomposition results and enqueues child evaluations.
type UseCase struct {
	tickets      output.TicketRepository
	trackers     output.TicketTrackerRepository
	ticketAgents output.TicketAgentRepository
	append       interfaces.TicketEventAppendService
	dispatch     interfaces.JobDispatchService
	broadcast    interfaces.BroadcastService
	ticketMove   ticketmove.TicketMoveService
	cfg          Config
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	ticketAgents output.TicketAgentRepository,
	appendSvc interfaces.TicketEventAppendService,
	dispatch interfaces.JobDispatchService,
	broadcast interfaces.BroadcastService,
	ticketMove ticketmove.TicketMoveService,
	cfg Config,
) *UseCase {
	return &UseCase{
		tickets: tickets, trackers: trackers, ticketAgents: ticketAgents,
		append: appendSvc, dispatch: dispatch, broadcast: broadcast,
		ticketMove: ticketMove, cfg: cfg,
	}
}
