package delete

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets       output.TicketRepository
	ticketMembers output.TicketMemberRepository
	sessionState  output.SessionStateRepository
}

func NewUseCase(
	tickets output.TicketRepository,
	ticketMembers output.TicketMemberRepository,
	sessionState output.SessionStateRepository,
) *UseCase {
	if tickets == nil || ticketMembers == nil || sessionState == nil {
		panic("delete sessioninbound: required dependency is nil")
	}
	return &UseCase{
		tickets:       tickets,
		ticketMembers: ticketMembers,
		sessionState:  sessionState,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
