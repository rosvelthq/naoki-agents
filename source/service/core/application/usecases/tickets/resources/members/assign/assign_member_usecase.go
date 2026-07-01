package assign

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	trackers       output.TicketTrackerRepository
	tickets        output.TicketRepository
	projectMembers output.ProjectMemberRepository
	ticketMembers  output.TicketMemberRepository
	broadcast      interfaces.BroadcastService
}

func NewUseCase(
	trackers output.TicketTrackerRepository,
	tickets output.TicketRepository,
	projectMembers output.ProjectMemberRepository,
	ticketMembers output.TicketMemberRepository,
	broadcast interfaces.BroadcastService,
) *UseCase {
	return &UseCase{
		trackers:       trackers,
		tickets:        tickets,
		projectMembers: projectMembers,
		ticketMembers:  ticketMembers,
		broadcast:      broadcast,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
