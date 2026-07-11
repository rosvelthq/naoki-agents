package transition

import (
	"naokiagents/service/core/application/interfaces"
	"time"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets       output.TicketRepository
	ticketMembers output.TicketMemberRepository
	sessionState  output.SessionStateRepository
	environments  output.EnvironmentRepository
	lifecycle     interfaces.EnvironmentLifecycleService
	broadcast     interfaces.BroadcastService
	leaseTimeout  time.Duration
}

func NewUseCase(
	tickets output.TicketRepository,
	ticketMembers output.TicketMemberRepository,
	sessionState output.SessionStateRepository,
	environments output.EnvironmentRepository,
	lifecycle interfaces.EnvironmentLifecycleService,
	broadcast interfaces.BroadcastService,
	leaseTimeout time.Duration,
) *UseCase {
	if tickets == nil || ticketMembers == nil || sessionState == nil {
		panic("transition session: required dependency is nil")
	}
	if leaseTimeout <= 0 {
		leaseTimeout = 10 * time.Minute
	}
	return &UseCase{
		tickets:       tickets,
		ticketMembers: ticketMembers,
		sessionState:  sessionState,
		environments:  environments,
		lifecycle:     lifecycle,
		broadcast:     broadcast,
		leaseTimeout:  leaseTimeout,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
