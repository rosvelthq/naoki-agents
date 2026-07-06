// Package publishticket implements the manual "Publish" action: it squash-merges
// the PR(s) opened for a ticket and moves the ticket to DONE. It is the manual
// counterpart to code-review auto-merge and shares the same VCS merge primitive
// (VCSProvider.MergePR). PR coordinates come from TicketPullRequestRepository,
// persisted at EXECUTION publish time, so this works in all code-review modes
// (including "review disabled").
package publishticket

import (
	"naokiagents/service/core/application/interfaces"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets      output.TicketRepository
	pullRequests output.TicketPullRequestRepository
	vcs          output.VCSProviderRegistry
	ticketMove   ticketmove.TicketMoveService
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	tickets output.TicketRepository,
	pullRequests output.TicketPullRequestRepository,
	vcs output.VCSProviderRegistry,
	ticketMove ticketmove.TicketMoveService,
) *UseCase {
	return &UseCase{
		tickets:      tickets,
		pullRequests: pullRequests,
		vcs:          vcs,
		ticketMove:   ticketMove,
	}
}
