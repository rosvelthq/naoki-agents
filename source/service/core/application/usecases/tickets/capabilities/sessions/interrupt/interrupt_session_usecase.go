package interrupt

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets       output.TicketRepository
	ticketMembers output.TicketMemberRepository
	sessionState  output.SessionStateRepository
	turnGate      interfaces.TurngateService
}

func NewUseCase(
	tickets output.TicketRepository,
	ticketMembers output.TicketMemberRepository,
	sessionState output.SessionStateRepository,
	turnGate interfaces.TurngateService,
) *UseCase {
	if tickets == nil || ticketMembers == nil || sessionState == nil {
		panic("interrupt session: required dependency is nil")
	}
	return &UseCase{
		tickets:       tickets,
		ticketMembers: ticketMembers,
		sessionState:  sessionState,
		turnGate:      turnGate,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
