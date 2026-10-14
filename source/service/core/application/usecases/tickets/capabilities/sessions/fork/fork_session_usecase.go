package fork

import (
	"context"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/conversations"
)

type Conversations interface {
	ForkThread(context.Context, conversations.ForkThread) (conversations.Thread, error)
	UpdateThread(context.Context, conversations.UpdateThread) (conversations.Thread, error)
}

type FinishedTurnResolver interface {
	ResolveFinishedTurn(context.Context, string, string, string) (interfaces.SessionFinishedTurn, error)
}

type Options struct {
	LeaseTimeout time.Duration
}

type UseCase struct {
	trackers      output.TicketTrackerRepository
	tickets       output.TicketRepository
	members       output.TicketMemberRepository
	sessionState  output.SessionStateRepository
	conversations Conversations
	turns         FinishedTurnResolver
	links         output.VCSRepositoryLinkRepository
	installations output.VCSInstallationRepository
	vcs           output.VCSProviderRegistry
	broadcast     interfaces.BroadcastService
	leaseTimeout  time.Duration
}

func NewUseCase(
	trackers output.TicketTrackerRepository,
	tickets output.TicketRepository,
	members output.TicketMemberRepository,
	sessionState output.SessionStateRepository,
	conv Conversations,
	turns FinishedTurnResolver,
	links output.VCSRepositoryLinkRepository,
	installations output.VCSInstallationRepository,
	vcs output.VCSProviderRegistry,
	broadcast interfaces.BroadcastService,
	opts Options,
) *UseCase {
	if trackers == nil || tickets == nil || members == nil || sessionState == nil || conv == nil || turns == nil || links == nil || installations == nil || vcs == nil {
		panic("fork session: required dependency is nil")
	}
	return &UseCase{
		trackers: trackers, tickets: tickets, members: members, sessionState: sessionState,
		conversations: conv, turns: turns, links: links, installations: installations,
		vcs: vcs, broadcast: broadcast, leaseTimeout: opts.LeaseTimeout,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
