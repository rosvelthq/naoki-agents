package create

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	trackers     output.TicketTrackerRepository
	tickets      output.TicketRepository
	members      output.TicketMemberRepository
	ticketAgents output.TicketAgentRepository
	orgAgents    output.OrgAgentRepository
	broadcast    interfaces.BroadcastService
	entitlements interfaces.EntitlementsService
}

func NewUseCase(
	trackers output.TicketTrackerRepository,
	tickets output.TicketRepository,
	members output.TicketMemberRepository,
	ticketAgents output.TicketAgentRepository,
	orgAgents output.OrgAgentRepository,
	broadcast interfaces.BroadcastService,
	entitlements interfaces.EntitlementsService,
) *UseCase {
	if entitlements == nil {
		panic("create: entitlements service is required")
	}
	if members == nil {
		panic("create: ticket member repository is required")
	}
	return &UseCase{
		trackers: trackers, tickets: tickets, members: members, ticketAgents: ticketAgents,
		orgAgents: orgAgents, broadcast: broadcast, entitlements: entitlements,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
