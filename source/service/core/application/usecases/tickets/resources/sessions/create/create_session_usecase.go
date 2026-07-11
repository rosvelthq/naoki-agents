package create

import (
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	projects      output.ProjectRepository
	trackers      output.TicketTrackerRepository
	tickets       output.TicketRepository
	ticketMembers output.TicketMemberRepository
	sessionState  output.SessionStateRepository
	broadcast     interfaces.BroadcastService
}

func NewUseCase(
	projects output.ProjectRepository,
	trackers output.TicketTrackerRepository,
	tickets output.TicketRepository,
	ticketMembers output.TicketMemberRepository,
	sessionState output.SessionStateRepository,
	broadcast interfaces.BroadcastService,
) *UseCase {
	if projects == nil || trackers == nil || tickets == nil || ticketMembers == nil || sessionState == nil {
		panic("create session: required dependency is nil")
	}
	return &UseCase{
		projects:      projects,
		trackers:      trackers,
		tickets:       tickets,
		ticketMembers: ticketMembers,
		sessionState:  sessionState,
		broadcast:     broadcast,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
