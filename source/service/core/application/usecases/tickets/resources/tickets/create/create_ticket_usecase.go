package create

import (
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	trackers     output.TicketTrackerRepository
	tickets      output.TicketRepository
	ticketAgents output.TicketAgentRepository
	broadcast    interfaces.BroadcastService
}

func NewUseCase(
	trackers output.TicketTrackerRepository,
	tickets output.TicketRepository,
	ticketAgents output.TicketAgentRepository,
	broadcast interfaces.BroadcastService,
) *UseCase {
	return &UseCase{trackers: trackers, tickets: tickets, ticketAgents: ticketAgents, broadcast: broadcast}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
