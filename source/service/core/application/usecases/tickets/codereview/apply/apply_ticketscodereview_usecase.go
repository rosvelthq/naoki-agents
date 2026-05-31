package apply

import (
	"naokiagents/service/core/application/interfaces"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets    output.TicketRepository
	trackers   output.TicketTrackerRepository
	events     output.TicketEventRepository
	dispatch   interfaces.JobDispatchService
	broadcast  interfaces.BroadcastService
	ticketMove ticketmove.TicketMoveService
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	events output.TicketEventRepository,
	dispatch interfaces.JobDispatchService,
	broadcast interfaces.BroadcastService,
	ticketMove ticketmove.TicketMoveService,
) *UseCase {
	return &UseCase{
		tickets:    tickets,
		trackers:   trackers,
		events:     events,
		dispatch:   dispatch,
		broadcast:  broadcast,
		ticketMove: ticketMove,
	}
}
