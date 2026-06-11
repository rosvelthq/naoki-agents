package enqueue

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue"
	evalenqueue "naokiagents/service/core/application/library/jobenqueue/ticketsevaluation"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// Config is reserved for test overrides (unused in v1).
type Config struct{}

// UseCase wires the "transition → enqueue" flow. The payload it writes
// carries only the ticket UUID; the worker resolves the full topology
// (project, repos, installations) from the domain at Execute time so the
// queue row stays minimal — see evaluation/library/payload.Payload for the why.
//
// Repo-link existence is still verified here so a ticket on a project
// with no linked repos does not pollute the queue with a doomed job.
type UseCase struct {
	tickets      output.TicketRepository
	ticketAgents output.TicketAgentRepository
	trackers     output.TicketTrackerRepository
	links        output.VCSRepositoryLinkRepository
	dispatch     interfaces.JobDispatchService
	cfg          Config
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	tickets output.TicketRepository,
	ticketAgents output.TicketAgentRepository,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	dispatch interfaces.JobDispatchService,
	cfg Config,
) *UseCase {
	return &UseCase{
		tickets:      tickets,
		ticketAgents: ticketAgents,
		trackers:     trackers,
		links:        links,
		dispatch:     dispatch,
		cfg:          cfg,
	}
}

// Execute validates the workable rule, verifies the project has at least
// one linked repo, and enqueues a minimal-payload EVALUATION job.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.TicketID == "" {
		return Response{}, fmt.Errorf("ticket_id is required")
	}

	t, err := u.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return Response{}, fmt.Errorf("ticket not found: %s", cmd.TicketID)
	}

	workable, err := u.isWorkable(ctx, t)
	if err != nil {
		return Response{}, err
	}
	if !workable {
		return Response{Enqueued: false}, nil
	}

	projectID, err := u.resolveProjectWithRepoLinks(ctx, t)
	if err != nil {
		return Response{}, err
	}
	if projectID == "" {
		return Response{Enqueued: false}, nil
	}

	stored, err := u.dispatch.Enqueue(ctx, evalenqueue.JobRequest{
		JobConfiguration: jobenqueue.JobConfiguration{CustomPriority: t.Priority},
		Tickets:          []string{t.ID},
		ProjectID:        projectID,
	})
	if err != nil {
		return Response{}, fmt.Errorf("enqueue: %w", err)
	}
	return Response{Enqueued: true, JobID: stored[0].ID}, nil
}

// isWorkable: TODO + any ACTIVE org agent assigned (D-20).
func (u *UseCase) isWorkable(ctx context.Context, t *ticket.Ticket) (bool, error) {
	if t.Status != ticket.StatusToDo {
		return false, nil
	}
	ok, err := u.ticketAgents.HasActiveAssignment(ctx, t.ID)
	if err != nil {
		return false, fmt.Errorf("check ticket agent: %w", err)
	}
	return ok, nil
}

// resolveProjectWithRepoLinks resolves the ticket's tracker → project
// → links and returns the project ID when at least one link exists.
func (u *UseCase) resolveProjectWithRepoLinks(ctx context.Context, t *ticket.Ticket) (string, error) {
	tracker, err := u.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return "", fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return "", fmt.Errorf("tracker not found: %s", t.TicketTrackerID)
	}
	repoLinks, err := u.links.ListByProject(ctx, tracker.ProjectID)
	if err != nil {
		return "", fmt.Errorf("list repo links: %w", err)
	}
	if len(repoLinks) == 0 {
		return "", nil
	}
	return tracker.ProjectID, nil
}
