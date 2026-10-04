package interrupt

import (
	"naokiagents/service/core/application/interfaces"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets       output.TicketRepository
	ticketMembers output.TicketMemberRepository
	sessionState  output.SessionStateRepository
	conversations sessionlib.ConversationHistory
	turnGate      interfaces.TurngateService
}

func NewUseCase(
	tickets output.TicketRepository,
	ticketMembers output.TicketMemberRepository,
	sessionState output.SessionStateRepository,
	conversations sessionlib.ConversationHistory,
	turnGate interfaces.TurngateService,
) *UseCase {
	if tickets == nil || ticketMembers == nil || sessionState == nil || conversations == nil {
		panic("interrupt session: required dependency is nil")
	}
	return &UseCase{
		tickets:       tickets,
		ticketMembers: ticketMembers,
		sessionState:  sessionState,
		conversations: conversations,
		turnGate:      turnGate,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
