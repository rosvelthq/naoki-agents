package ticketmove

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue"
	evalenqueue "naokiagents/service/core/application/library/jobenqueue/ticketsevaluation"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// EvalEnqueueResult signals whether a TICKETS_EVALUATION job row was produced.
// A not-workable ticket returns Enqueued=false with no error.
type EvalEnqueueResult struct {
	Enqueued bool
	JobID    string
}

// EvalEnqueuer validates the workable rule, verifies the project has at least
// one linked repo, and enqueues a minimal-payload EVALUATION job.
type EvalEnqueuer struct {
	tickets      output.TicketRepository
	ticketAgents output.TicketAgentRepository
	trackers     output.TicketTrackerRepository
	links        output.VCSRepositoryLinkRepository
	dispatch     interfaces.JobDispatchService
	agentic      bool
}

// NewEvalEnqueuer wires evaluation enqueue coordination used after ticket moves
// and when a project gains its first repo link.
func NewEvalEnqueuer(
	tickets output.TicketRepository,
	ticketAgents output.TicketAgentRepository,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	dispatch interfaces.JobDispatchService,
	agentic bool,
) *EvalEnqueuer {
	return &EvalEnqueuer{
		tickets:      tickets,
		ticketAgents: ticketAgents,
		trackers:     trackers,
		links:        links,
		dispatch:     dispatch,
		agentic:      agentic,
	}
}

// EnqueueIfWorkable enqueues TICKETS_EVALUATION when the ticket is workable.
func (e *EvalEnqueuer) EnqueueIfWorkable(ctx context.Context, ticketID string) (EvalEnqueueResult, error) {
	if !e.agentic {
		return EvalEnqueueResult{Enqueued: false}, nil
	}
	if ticketID == "" {
		return EvalEnqueueResult{}, fmt.Errorf("ticket_id is required")
	}

	t, err := e.tickets.GetByID(ctx, ticketID)
	if err != nil {
		return EvalEnqueueResult{}, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return EvalEnqueueResult{}, fmt.Errorf("ticket not found: %s", ticketID)
	}
	if t.IsInteractive() {
		return EvalEnqueueResult{Enqueued: false}, nil
	}

	workable, err := e.isWorkable(ctx, t)
	if err != nil {
		return EvalEnqueueResult{}, err
	}
	if !workable {
		return EvalEnqueueResult{Enqueued: false}, nil
	}

	projectID, err := e.resolveProjectWithRepoLinks(ctx, t)
	if err != nil {
		return EvalEnqueueResult{}, err
	}
	if projectID == "" {
		return EvalEnqueueResult{Enqueued: false}, nil
	}

	tracker, err := e.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return EvalEnqueueResult{}, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return EvalEnqueueResult{}, fmt.Errorf("tracker not found: %s", t.TicketTrackerID)
	}

	stored, err := e.dispatch.Enqueue(ctx, evalenqueue.JobRequest{
		JobConfiguration: jobenqueue.JobConfiguration{
			OrgID:          tracker.OrganizationID,
			CustomPriority: t.Priority,
		},
		Tickets:   []string{t.ID},
		ProjectID: projectID,
	})
	if err != nil {
		return EvalEnqueueResult{}, fmt.Errorf("enqueue: %w", err)
	}
	return EvalEnqueueResult{Enqueued: true, JobID: stored[0].ID}, nil
}

func (e *EvalEnqueuer) isWorkable(ctx context.Context, t *ticket.Ticket) (bool, error) {
	ok, err := e.ticketAgents.HasActiveAssignment(ctx, t.ID)
	if err != nil {
		return false, fmt.Errorf("check ticket agent: %w", err)
	}
	if !ok {
		return false, nil
	}
	switch t.Status {
	case ticket.StatusToDo:
		return true, nil
	case ticket.StatusBlocked:
		if t.Agentic == nil {
			return false, nil
		}
		switch *t.Agentic {
		case ticket.AgenticDependency, ticket.AgenticProactive:
			return true, nil
		default:
			return false, nil
		}
	default:
		return false, nil
	}
}

func (e *EvalEnqueuer) resolveProjectWithRepoLinks(ctx context.Context, t *ticket.Ticket) (string, error) {
	tracker, err := e.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return "", fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return "", fmt.Errorf("tracker not found: %s", t.TicketTrackerID)
	}
	repoLinks, err := e.links.ListByProject(ctx, tracker.ProjectID)
	if err != nil {
		return "", fmt.Errorf("list repo links: %w", err)
	}
	if len(repoLinks) == 0 {
		return "", nil
	}
	return tracker.ProjectID, nil
}
