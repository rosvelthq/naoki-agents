// Package publish moves the apply-side state of a completed EXECUTION
// attempt out into the world: opens pull requests, posts a tracker comment,
// and enqueues CODE_REVIEW jobs per opened PR.
//
// Idempotency: the per-attempt marker `<!-- naoki-execution:<attemptID> -->`
// is embedded in both the PR body and the tracker comment.
//
// TicketMoveService is required when CODE_REVIEW jobs are enqueued (sets
// agentic=queued on IN_REVIEW). Wire must inject it; nil returns an error
// from markCodeReviewQueued when CODE_REVIEW jobs are enqueued (sets
// agentic=queued on IN_REVIEW). GaveUp/Failed paths only post tracker
// comments and do not require ticketMove.
//
// Flow: docs/source/service/flows/jobs/run-ticket-execution.md
package publish

import (
	"naokiagents/service/core/application/interfaces"
	dependencyanalyzer "naokiagents/service/core/application/services/dependencyanalyzer"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets           output.TicketRepository
	trackers          output.TicketTrackerRepository
	vcs               output.VCSProviderRegistry
	dispatch          interfaces.JobDispatchService
	broadcast         interfaces.BroadcastService
	ticketMove        ticketmove.TicketMoveService
	deps              dependencyanalyzer.Service
	pullRequests      output.TicketPullRequestRepository
	codeReviewEnabled bool
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase wires publish. ticketMove must be non-nil when CODE_REVIEW
// jobs are enqueued (see package doc).
func NewUseCase(
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	vcs output.VCSProviderRegistry,
	dispatch interfaces.JobDispatchService,
	broadcast interfaces.BroadcastService,
	ticketMove ticketmove.TicketMoveService,
	deps dependencyanalyzer.Service,
) *UseCase {
	return &UseCase{
		tickets:           tickets,
		trackers:          trackers,
		vcs:               vcs,
		dispatch:          dispatch,
		broadcast:         broadcast,
		ticketMove:        ticketMove,
		deps:              deps,
		codeReviewEnabled: true,
	}
}

// WithCodeReviewEnabled toggles automated code review. When false, opened PRs
// do not enqueue CODE_REVIEW jobs; the ticket is moved to IN_REVIEW to await a
// manual accept. Defaults to true.
func (u *UseCase) WithCodeReviewEnabled(enabled bool) *UseCase {
	u.codeReviewEnabled = enabled
	return u
}

// WithPullRequestRepo persists opened PRs so later actions (manual publish/
// merge) can locate them. Optional: when nil, PRs are not persisted.
func (u *UseCase) WithPullRequestRepo(repo output.TicketPullRequestRepository) *UseCase {
	u.pullRequests = repo
	return u
}
