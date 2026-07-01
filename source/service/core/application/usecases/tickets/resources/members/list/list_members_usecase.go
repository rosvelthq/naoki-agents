package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets       output.TicketRepository
	ticketMembers output.TicketMemberRepository
}

func NewUseCase(tickets output.TicketRepository, ticketMembers output.TicketMemberRepository) *UseCase {
	return &UseCase{tickets: tickets, ticketMembers: ticketMembers}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
