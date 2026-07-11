package get

import (
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	trackers      output.TicketTrackerRepository
	tickets       output.TicketRepository
	ticketMembers output.TicketMemberRepository
	sessionState  output.SessionStateRepository
}

func NewUseCase(
	trackers output.TicketTrackerRepository,
	tickets output.TicketRepository,
	ticketMembers output.TicketMemberRepository,
	sessionState output.SessionStateRepository,
) *UseCase {
	if trackers == nil || tickets == nil || ticketMembers == nil || sessionState == nil {
		panic("get session: required dependency is nil")
	}
	return &UseCase{
		trackers:      trackers,
		tickets:       tickets,
		ticketMembers: ticketMembers,
		sessionState:  sessionState,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
