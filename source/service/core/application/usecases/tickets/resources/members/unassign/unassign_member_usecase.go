package unassign

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets       output.TicketRepository
	ticketMembers output.TicketMemberRepository
	broadcast     interfaces.BroadcastService
}

func NewUseCase(
	tickets output.TicketRepository,
	ticketMembers output.TicketMemberRepository,
	broadcast interfaces.BroadcastService,
) *UseCase {
	return &UseCase{tickets: tickets, ticketMembers: ticketMembers, broadcast: broadcast}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
