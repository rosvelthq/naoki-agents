// Package branchstatus reports the live branch state for a ticket's open PRs.
package get

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets       output.TicketRepository
	events        output.TicketEventRepository
	vcs           output.VCSProviderRegistry
	trackers      output.TicketTrackerRepository
	links         output.VCSRepositoryLinkRepository
	installations output.VCSInstallationRepository
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	tickets output.TicketRepository,
	events output.TicketEventRepository,
	vcs output.VCSProviderRegistry,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	installations output.VCSInstallationRepository,
) *UseCase {
	return &UseCase{
		tickets:       tickets,
		events:        events,
		vcs:           vcs,
		trackers:      trackers,
		links:         links,
		installations: installations,
	}
}
