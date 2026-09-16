// Package publishticket implements the manual "Publish" action: it squash-merges
// the PR(s) opened for a ticket and moves the ticket to DONE. It is the manual
// counterpart to code-review auto-merge and shares the same VCS merge primitive
// (VCSProvider.MergePR).
//
// After a successful merge it enqueues Naoki Actions (TICKET_ACTION_RUN) so
// migrations apply to the linked Supabase project — keeping git and DB aligned.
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
	actionRuns    output.ActionRunRepository
	actionBinds   output.ActionBindingRepository
	dispatch      interfaces.JobDispatchService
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

// WithActionRuns enables post-merge Naoki Actions enqueue (supabase_on_merge).
func (u *UseCase) WithActionRuns(
	runs output.ActionRunRepository,
	bindings output.ActionBindingRepository,
	dispatch interfaces.JobDispatchService,
) *UseCase {
	u.actionRuns = runs
	u.actionBinds = bindings
	u.dispatch = dispatch
	return u
}
