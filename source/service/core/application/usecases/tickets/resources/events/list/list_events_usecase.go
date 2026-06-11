package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	trackers output.TicketTrackerRepository
	tickets  output.TicketRepository
	events   output.TicketEventRepository
}

func NewUseCase(
	trackers output.TicketTrackerRepository,
	tickets output.TicketRepository,
	events output.TicketEventRepository,
) *UseCase {
	return &UseCase{trackers: trackers, tickets: tickets, events: events}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
