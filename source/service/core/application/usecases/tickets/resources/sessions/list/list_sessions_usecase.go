package list

import (
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	projects      output.ProjectRepository
	tickets       output.TicketRepository
	ticketMembers output.TicketMemberRepository
	sessionState  output.SessionStateRepository
}

func NewUseCase(
	projects output.ProjectRepository,
	tickets output.TicketRepository,
	ticketMembers output.TicketMemberRepository,
	sessionState output.SessionStateRepository,
) *UseCase {
	if projects == nil || tickets == nil || ticketMembers == nil || sessionState == nil {
		panic("list sessions: required dependency is nil")
	}
	return &UseCase{
		projects:      projects,
		tickets:       tickets,
		ticketMembers: ticketMembers,
		sessionState:  sessionState,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
