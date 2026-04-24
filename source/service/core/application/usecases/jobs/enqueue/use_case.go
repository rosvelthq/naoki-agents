package enqueue

import (
	"context"
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	processevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/process"
	"naokiagents/service/core/domain/agent"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// Config tunes the use case. Zero values are fine for v1 — the Naoki
// agent UUID comes from the built-in [agent.FullstackAgentID] unless
// overridden (test-only).
type Config struct {
	// NaokiAgentID is the UUID of the agent whose assignment marks a
	// ticket as "workable for Naoki". Empty selects [agent.FullstackAgentID].
	NaokiAgentID string
}

// UseCase wires the "transition → enqueue" flow. The payload it writes
// carries only the ticket UUID; the worker resolves the full topology
// (project, repos, installations) from the domain at Execute time so the
// queue row stays minimal — see [processevaluation.Payload] for the why.
//
// Repo-link existence is still verified here so a ticket on a project
// with no linked repos does not pollute the queue with a doomed job.
type UseCase struct {
	tickets  output.TicketRepository
	trackers output.TicketTrackerRepository
	projects output.ProjectRepository
	links    output.VCSRepositoryLinkRepository
	queue    output.JobQueue
	cfg      Config
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase constructs the use case. Every port is required.
func NewUseCase(
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	projects output.ProjectRepository,
	links output.VCSRepositoryLinkRepository,
	queue output.JobQueue,
	cfg Config,
) *UseCase {
	if cfg.NaokiAgentID == "" {
		cfg.NaokiAgentID = agent.FullstackAgentID
	}
	return &UseCase{
		tickets:  tickets,
		trackers: trackers,
		projects: projects,
		links:    links,
		queue:    queue,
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

	payloadBytes, err := json.Marshal(processevaluation.Payload{Tickets: []string{t.ID}})
	if err != nil {
		return Response{}, fmt.Errorf("marshal payload: %w", err)
	}

	newJob, err := job.New(job.KindEvaluation, payloadBytes, idempotencyKey(t.ID))
	if err != nil {
		return Response{}, fmt.Errorf("construct job: %w", err)
	}
	// Serialize evaluations per project — the queue's Claim honors
	// LockKey so two EVALUATION rows for the same project can never
	// RUN concurrently, even across multiple worker processes.
	newJob.LockKey = "project:" + projectID
	stored, err := u.queue.Enqueue(ctx, *newJob)
	if err != nil {
		return Response{}, fmt.Errorf("enqueue: %w", err)
	}
	return Response{Enqueued: true, JobID: stored.ID}, nil
}

// isWorkable applies the plan-02 rule: ticket is in TODO AND assigned to
// the Naoki agent.
func (u *UseCase) isWorkable(t *ticket.Ticket) bool {
	if t.Status != ticket.StatusTodo {
		return false
	}
	if t.AssignedAgentID == nil || *t.AssignedAgentID != u.cfg.NaokiAgentID {
		return false
	}
	return true
}

// resolveProjectWithRepoLinks resolves the ticket's tracker → first project
// → links and returns the project ID when at least one link exists. An
// empty return (with nil error) means the ticket is not enqueueable —
// either no project or no linked repos. Same v1 limitation as the
// worker: trackers are organization-scoped so we pick the org's first
// project until the schema gains a direct ticket→project link.
//
// The project ID is the input to the job's lock_key, so serializing
// evaluations "per project" only makes sense once we have it resolved.
func (u *UseCase) resolveProjectWithRepoLinks(ctx context.Context, t *ticket.Ticket) (string, error) {
	tracker, err := u.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return "", fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return "", fmt.Errorf("tracker not found: %s", t.TicketTrackerID)
	}
	ps, _, err := u.projects.List(ctx, tracker.OrganizationID, 0, 1)
	if err != nil {
		return "", fmt.Errorf("list projects: %w", err)
	}
	if len(ps) == 0 {
		return "", nil
	}
	repoLinks, err := u.links.ListByProject(ctx, tracker.OrganizationID, ps[0].ID)
	if err != nil {
		return "", fmt.Errorf("list repo links: %w", err)
	}
	if len(repoLinks) == 0 {
		return "", nil
	}
	return ps[0].ID, nil
}

// idempotencyKey is the plan-02 convention: ticket UUID keyed on kind.
func idempotencyKey(ticketID string) string {
	return "ticket:" + ticketID + ":evaluation"
}
