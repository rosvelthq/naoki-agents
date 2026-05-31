package publish

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets   output.TicketRepository
	vcs       output.VCSProviderRegistry
	broadcast interfaces.BroadcastService
	autoMerge bool
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(tickets output.TicketRepository, vcs output.VCSProviderRegistry, broadcast interfaces.BroadcastService, autoMerge bool) *UseCase {
	return &UseCase{tickets: tickets, vcs: vcs, broadcast: broadcast, autoMerge: autoMerge}
}
