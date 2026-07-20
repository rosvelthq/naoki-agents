// Package publishticket implements the manual "Publish" action: it squash-merges
// the PR(s) opened for a ticket and moves the ticket to DONE. It is the manual
// counterpart to code-review auto-merge and shares the same VCS merge primitive
// (VCSProvider.MergePR).
//
// The ticket's PRs are derived from the append-only event log (tkt_events): the
// EXECUTED events written at publish time already carry each PR's coordinates
// (repo, number, url, installation). There is no separate synced table — the
// list is computed from the log, and each PR's live state (already merged /
// closed) is read from the provider, whose source of truth is the platform
// itself. This avoids keeping a second, drift-prone copy of PR state.
package publishticket

import (
	"naokiagents/service/core/application/interfaces"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets       output.TicketRepository
	events        output.TicketEventRepository
	vcs           output.VCSProviderRegistry
	ticketMove    ticketmove.TicketMoveService
	trackers      output.TicketTrackerRepository
	links         output.VCSRepositoryLinkRepository
	installations output.VCSInstallationRepository
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	tickets output.TicketRepository,
	events output.TicketEventRepository,
	vcs output.VCSProviderRegistry,
	ticketMove ticketmove.TicketMoveService,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	installations output.VCSInstallationRepository,
) *UseCase {
	return &UseCase{
		tickets:       tickets,
		events:        events,
		vcs:           vcs,
		ticketMove:    ticketMove,
		trackers:      trackers,
		links:         links,
		installations: installations,
	}
}
