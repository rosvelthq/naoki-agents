package list

import (
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	trackers      output.TicketTrackerRepository
	tickets       output.TicketRepository
	ticketMembers output.TicketMemberRepository
}

func NewUseCase(
	trackers output.TicketTrackerRepository,
	tickets output.TicketRepository,
	ticketMembers output.TicketMemberRepository,
) *UseCase {
	return &UseCase{trackers: trackers, tickets: tickets, ticketMembers: ticketMembers}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
