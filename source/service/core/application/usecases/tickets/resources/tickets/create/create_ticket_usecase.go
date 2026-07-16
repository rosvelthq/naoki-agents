package create

import (
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	trackers     output.TicketTrackerRepository
	tickets      output.TicketRepository
	ticketAgents output.TicketAgentRepository
	broadcast    interfaces.BroadcastService
	// ticketMembers and sessionState are only required to create INTERACTIVE
	// session tickets. They may be nil when the use case is wired without session
	// support; in that case Kind="INTERACTIVE" commands return an error.
	ticketMembers output.TicketMemberRepository
	sessionState  output.SessionStateRepository
}

func NewUseCase(
	trackers output.TicketTrackerRepository,
	tickets output.TicketRepository,
	ticketAgents output.TicketAgentRepository,
	broadcast interfaces.BroadcastService,
	ticketMembers output.TicketMemberRepository,
	sessionState output.SessionStateRepository,
) *UseCase {
	return &UseCase{
		trackers:      trackers,
		tickets:       tickets,
		ticketAgents:  ticketAgents,
		broadcast:     broadcast,
		ticketMembers: ticketMembers,
		sessionState:  sessionState,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
