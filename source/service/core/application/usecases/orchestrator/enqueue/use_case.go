package enqueue

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	evalenqueue "naokiagents/service/core/application/library/jobenqueue/ticketsevaluation"
	"naokiagents/service/core/domain/agent"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// Config tunes the use case. Zero values are fine — [agent.IsBuiltin] covers
// all built-in agent IDs; NaokiAgentID is kept for test-only overrides that
// inject a synthetic ID without registering it as a built-in.
type Config struct {
	// NaokiAgentID, when non-empty, restricts workability to this single agent
	// UUID. Leave empty in production so [agent.IsBuiltin] matches all built-ins.
	NaokiAgentID string
}

// UseCase wires the "transition → enqueue" flow. The payload it writes
// carries only the ticket UUID; the worker resolves the full topology
// (project, repos, installations) from the domain at Execute time so the
// queue row stays minimal — see evaluation/library/payload.Payload for the why.
//
// Repo-link existence is still verified here so a ticket on a project
// with no linked repos does not pollute the queue with a doomed job.
type UseCase struct {
	tickets  output.TicketRepository
	trackers output.TicketTrackerRepository
	links    output.VCSRepositoryLinkRepository
	dispatch interfaces.JobDispatchService
	cfg      Config
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	dispatch interfaces.JobDispatchService,
	cfg Config,
) *UseCase {
	return &UseCase{
		tickets:  tickets,
		trackers: trackers,
		links:    links,
		dispatch: dispatch,
		cfg:      cfg,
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

	if !u.isWorkable(t) {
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
		Tickets:   []string{t.ID},
		ProjectID: projectID,
	})
	if err != nil {
		return Response{}, fmt.Errorf("enqueue: %w", err)
	}
	return Response{Enqueued: true, JobID: stored[0].ID}, nil
}

// isWorkable applies the workable rule: ticket is in TODO AND is assigned to
// a built-in Naoki agent. When cfg.NaokiAgentID is set (test overrides) only
// that specific ID qualifies; otherwise [agent.IsBuiltin] covers all built-ins.
func (u *UseCase) isWorkable(t *ticket.Ticket) bool {
	if t.Status != ticket.StatusToDo {
		return false
	}
	if u.cfg.NaokiAgentID != "" {
		return t.AssignedAgentID != nil && *t.AssignedAgentID == u.cfg.NaokiAgentID
	}
	return agent.IsBuiltin(t.AssignedAgentID)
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
