package apply

import (
	"context"
	"fmt"
	"strings"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/application/library/jobenqueue"
	evalenqueue "naokiagents/service/core/application/library/jobenqueue/ticketsevaluation"
	execenqueue "naokiagents/service/core/application/library/jobenqueue/ticketsexecution"
	decompapplib "naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/apply/library"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketdecomposition"
	"naokiagents/service/core/domain/ticketevent"
)

func (u *UseCase) appendDecomposition(ctx context.Context, jobID, parentID string, att ticketdecomposition.Attempt, status ticketevent.Status) (string, error) {
	ids, err := u.append.Append(ctx, decompapplib.DecomposedAppendRequest{
		TicketID: parentID,
		Status:   status,
		JobID:    jobID,
		Attempt:  att,
	})
	if err != nil {
		return "", err
	}
	return ids[0], nil
}

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	var resp Response

	if cmd.JobID == "" {
		return resp, fmt.Errorf("applydecomposition: JobID is required")
	}
	if cmd.ParentID == "" {
		return resp, fmt.Errorf("applydecomposition: ParentID is required")
	}

	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{cmd.ParentID}, JobID: cmd.JobID, JobKind: string(job.KindDecomposition),
		Action: broadcastutil.ActionApplyingResults,
	})

	parent, err := u.tickets.GetByID(ctx, cmd.ParentID)
	if err != nil {
		return resp, fmt.Errorf("get parent ticket %s: %w", cmd.ParentID, err)
	}
	if parent == nil {
		return resp, fmt.Errorf("parent ticket not found: %s", cmd.ParentID)
	}
	if parent.IsInteractive() {
		return resp, fmt.Errorf("%w: ticket %s", ticket.ErrPipelineNotAllowed, parent.ID)
	}

	depth, err := u.depthOf(ctx, parent.ID)
	if err != nil {
		return resp, fmt.Errorf("compute depth: %w", err)
	}
	if depth >= MaxDecompositionDepth {
		return u.fallbackToExecution(ctx, cmd, parent, DepthExceededNote, true)
	}
	if len(cmd.Children) == 0 {
		return u.fallbackToExecution(ctx, cmd, parent, ExecuteAsUnitNote, false)
	}

	childIDs := make([]string, 0, len(cmd.Children))
	for i, c := range cmd.Children {
		child, err := ticket.NewTicket(parent.TicketTrackerID, c.Title, c.Body)
		if err != nil {
			return resp, fmt.Errorf("construct child %d: %w", i, err)
		}
		child.Status = ticket.StatusToDo
		child.Substatus = string(ticket.StatusToDo)
		child.Priority = parent.Priority
		if parent.AssignedAgentID != nil {
			agentID := *parent.AssignedAgentID
			child.AssignedAgentID = &agentID
		}
		id, err := u.tickets.Create(ctx, *child)
		if err != nil {
			return resp, fmt.Errorf("create child %d: %w", i, err)
		}
		if child.AssignedAgentID != nil {
			tracker, err := u.trackers.GetByID(ctx, parent.TicketTrackerID)
			if err != nil {
				return resp, fmt.Errorf("get tracker: %w", err)
			}
			if tracker == nil {
				return resp, fmt.Errorf("tracker not found: %s", parent.TicketTrackerID)
			}
			agentID := *child.AssignedAgentID
			if err := u.ticketAgents.SetAssignment(ctx, id, &agentID); err != nil {
				return resp, fmt.Errorf("set child agent %s: %w", id, err)
			}
		}
		if u.ticketMove != nil && child.AssignedAgentID != nil {
			tracker, err := u.trackers.GetByID(ctx, parent.TicketTrackerID)
			if err != nil {
				return resp, fmt.Errorf("get tracker: %w", err)
			}
			if tracker == nil {
				return resp, fmt.Errorf("tracker not found: %s", parent.TicketTrackerID)
			}
			queued := ticket.AgenticQueued
			if _, err := u.ticketMove.Move(ctx, id, ticket.MoveCommand{
				Status:    ticket.StatusToDo,
				Substatus: string(ticket.StatusToDo),
				Agentic:   &queued,
				Actor:     ticket.Actor{Kind: ticket.ActorBot, Name: string(job.KindDecomposition)},
				Reason:    "child ticket created for decomposition",
			}); err != nil {
				return resp, fmt.Errorf("child %s: move queued: %w", id, err)
			}
		}
		for _, label := range c.Labels {
			if err := u.tickets.AddLabel(ctx, id, label); err != nil {
				return resp, fmt.Errorf("add label %q to child %s: %w", label, id, err)
			}
		}
		childIDs = append(childIDs, id)
	}

	if err := u.tickets.LinkChildren(ctx, parent.ID, childIDs); err != nil {
		return resp, fmt.Errorf("link children: %w", err)
	}

	ref := cmd.JobID
	decID, err := u.appendDecomposition(ctx, cmd.JobID, parent.ID, ticketdecomposition.Attempt{
		ParentTicketID: parent.ID,
		JobID:          cmd.JobID,
		Summary:        cmd.Summary,
		Reasoning:      cmd.Reasoning,
		ChildTicketIDs: childIDs,
		Source:         ticketdecomposition.SourceAutomated,
		SourceRef:      &ref,
	}, ticketevent.StatusSucceeded)
	if err != nil {
		return resp, fmt.Errorf("append ticket_decomposition event: %w", err)
	}

	if u.ticketMove != nil {
		tracker, err := u.trackers.GetByID(ctx, parent.TicketTrackerID)
		if err != nil {
			return resp, fmt.Errorf("get tracker: %w", err)
		}
		if tracker == nil {
			return resp, fmt.Errorf("tracker not found: %s", parent.TicketTrackerID)
		}
		decomposing := ticket.AgenticDecomposing
		if _, err := u.ticketMove.Move(ctx, parent.ID, ticket.MoveCommand{
			Status:    ticket.StatusBlocked,
			Substatus: string(ticket.StatusBlocked),
			Agentic:   &decomposing,
			Actor:     ticket.Actor{Kind: ticket.ActorBot, Name: string(job.KindDecomposition)},
			Reason:    "decomposition waiting on children",
		}); err != nil {
			return resp, fmt.Errorf("transition parent to Blocked: %w", err)
		}
	}

	enqueued := make([]string, 0, len(childIDs))
	for _, id := range childIDs {
		jobID, err := u.enqueueEvaluation(ctx, parent, id)
		if err != nil {
			return resp, err
		}
		enqueued = append(enqueued, jobID)
	}

	resp.DecompositionID = decID
	resp.ChildTicketIDs = childIDs
	resp.EnqueuedJobIDs = enqueued
	return resp, nil
}

// fallbackToExecution records why split was skipped and enqueues EXECUTION so
// COMPLEX tickets never stall BLOCKED without a downstream job (IP-191 lesson).
func (u *UseCase) fallbackToExecution(
	ctx context.Context,
	cmd Command,
	parent *ticket.Ticket,
	auditReason string,
	depthExceeded bool,
) (Response, error) {
	var resp Response
	if strings.TrimSpace(cmd.EvaluationRef) == "" {
		return resp, fmt.Errorf("applydecomposition: EvaluationRef required for execution fallback")
	}

	ref := cmd.JobID
	decID, err := u.appendDecomposition(ctx, cmd.JobID, parent.ID, ticketdecomposition.Attempt{
		ParentTicketID: parent.ID,
		JobID:          cmd.JobID,
		Summary:        cmd.Summary,
		Reasoning:      auditReason,
		ChildTicketIDs: nil,
		Source:         ticketdecomposition.SourceAutomated,
		SourceRef:      &ref,
	}, ticketevent.StatusInfo)
	if err != nil {
		return resp, fmt.Errorf("audit decomposition fallback: %w", err)
	}

	if err := u.moveParentToExecutionReady(ctx, parent); err != nil {
		return resp, err
	}

	execJobID, err := u.enqueueExecution(ctx, parent, cmd.EvaluationRef)
	if err != nil {
		return resp, err
	}

	resp.DecompositionID = decID
	resp.DepthExceeded = depthExceeded
	resp.FallbackExecution = true
	resp.EnqueuedJobIDs = []string{execJobID}
	return resp, nil
}

func (u *UseCase) moveParentToExecutionReady(ctx context.Context, parent *ticket.Ticket) error {
	if u.ticketMove == nil {
		return nil
	}
	tracker, err := u.trackers.GetByID(ctx, parent.TicketTrackerID)
	if err != nil {
		return fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return fmt.Errorf("tracker not found: %s", parent.TicketTrackerID)
	}
	evaluated := ticket.AgenticEvaluated
	if _, err := u.ticketMove.Move(ctx, parent.ID, ticket.MoveCommand{
		Status:    ticket.StatusToDo,
		Substatus: string(ticket.StatusToDo),
		Agentic:   &evaluated,
		Actor:     ticket.Actor{Kind: ticket.ActorBot, Name: string(job.KindDecomposition)},
		Reason:    "decomposition skipped — execution fallback",
	}); err != nil {
		return fmt.Errorf("transition parent for execution fallback: %w", err)
	}
	return nil
}

func (u *UseCase) enqueueExecution(ctx context.Context, parent *ticket.Ticket, evaluationRef string) (string, error) {
	ref := evaluationRef
	cfg, err := u.jobConfigForTicket(ctx, parent)
	if err != nil {
		return "", err
	}
	req := execenqueue.JobRequest{
		JobConfiguration: cfg,
		TicketID:         parent.ID,
		EvaluationRef:    &ref,
	}
	stored, err := u.dispatch.Enqueue(ctx, req)
	if err != nil {
		return "", err
	}
	return stored[0].ID, nil
}

// depthOf walks CHILD_OF ancestors of ticketID and returns the number of
// hops to the root (0 = root, 1 = direct child of a decomposed ticket,
// etc.). The walk is bounded by MaxDecompositionDepth+1 so a corrupted
// ancestry cycle cannot loop forever.
func (u *UseCase) depthOf(ctx context.Context, ticketID string) (int, error) {
	cur := ticketID
	for hop := 0; hop <= MaxDecompositionDepth+1; hop++ {
		rels, _, err := u.tickets.ListRelations(ctx, cur, 0, 0)
		if err != nil {
			return 0, err
		}
		var parentID string
		for _, r := range rels {
			if r.Type == ticket.RelationChildOf && r.FromTicketID == cur {
				parentID = r.ToTicketID
				break
			}
		}
		if parentID == "" {
			return hop, nil
		}
		cur = parentID
	}
	return MaxDecompositionDepth + 1, nil
}

func (u *UseCase) enqueueEvaluation(ctx context.Context, parent *ticket.Ticket, childID string) (string, error) {
	cfg, err := u.jobConfigForTicket(ctx, parent)
	if err != nil {
		return "", err
	}
	req := evalenqueue.JobRequest{
		JobConfiguration: cfg,
		Tickets:          []string{childID},
	}
	if projectID, err := u.resolveProjectID(ctx, parent); err != nil {
		return "", err
	} else if projectID != "" {
		req.ProjectID = projectID
	}
	stored, err := u.dispatch.Enqueue(ctx, req)
	if err != nil {
		return "", err
	}
	return stored[0].ID, nil
}

func (u *UseCase) jobConfigForTicket(ctx context.Context, t *ticket.Ticket) (jobenqueue.JobConfiguration, error) {
	tracker, err := u.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return jobenqueue.JobConfiguration{}, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return jobenqueue.JobConfiguration{}, fmt.Errorf("tracker not found: %s", t.TicketTrackerID)
	}
	return jobenqueue.JobConfiguration{OrgID: tracker.OrganizationID}, nil
}

func (u *UseCase) resolveProjectID(ctx context.Context, parent *ticket.Ticket) (string, error) {
	tracker, err := u.trackers.GetByID(ctx, parent.TicketTrackerID)
	if err != nil {
		return "", fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return "", nil
	}
	return tracker.ProjectID, nil
}
