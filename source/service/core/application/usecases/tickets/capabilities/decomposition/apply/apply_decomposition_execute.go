package apply

import (
	"context"
	"fmt"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	evalenqueue "naokiagents/service/core/application/library/jobenqueue/ticketsevaluation"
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
	if len(cmd.Children) == 0 {
		return resp, fmt.Errorf("applydecomposition: no children")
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

	// 1. Depth gate. Walk ancestors via CHILD_OF and refuse past the cap.
	depth, err := u.depthOf(ctx, parent.ID)
	if err != nil {
		return resp, fmt.Errorf("compute depth: %w", err)
	}
	if depth >= MaxDecompositionDepth {
		// Audit-only path: record the refusal so the failure is visible
		// in the audit table, but skip child creation, parent
		// transition, and follow-up enqueues.
		ref := cmd.JobID
		decID, derr := u.appendDecomposition(ctx, cmd.JobID, parent.ID, ticketdecomposition.Attempt{
			ParentTicketID: parent.ID,
			JobID:          cmd.JobID,
			Summary:        cmd.Summary,
			Reasoning:      DepthExceededNote,
			ChildTicketIDs: nil,
			Source:         ticketdecomposition.SourceAutomated,
			SourceRef:      &ref,
		}, ticketevent.StatusInfo)
		if derr != nil {
			return resp, fmt.Errorf("audit depth-exceeded: %w", derr)
		}
		resp.DecompositionID = decID
		resp.DepthExceeded = true
		return resp, nil
	}

	// 2. Create child tickets, inheriting tracker_id and org agent assignment,
	//    priority from the parent. Status starts at TODO so the
	//    follow-up EVALUATION job's worker rule (workable = TODO+Naoki)
	//    matches immediately.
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
			if err := u.ticketAgents.SetAssignment(ctx, tracker.OrganizationID, id, &agentID); err != nil {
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
			if _, err := u.ticketMove.Move(ctx, tracker.OrganizationID, id, ticket.MoveCommand{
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

	// 3. Atomic CHILD_OF link batch.
	if err := u.tickets.LinkChildren(ctx, parent.ID, childIDs); err != nil {
		return resp, fmt.Errorf("link children: %w", err)
	}

	// 4. Append the audit row.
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

	// 5. Move parent → BLOCKED + DECOMPOSING (parent waits for children).
	if u.ticketMove != nil {
		tracker, err := u.trackers.GetByID(ctx, parent.TicketTrackerID)
		if err != nil {
			return resp, fmt.Errorf("get tracker: %w", err)
		}
		if tracker == nil {
			return resp, fmt.Errorf("tracker not found: %s", parent.TicketTrackerID)
		}
		decomposing := ticket.AgenticDecomposing
		if _, err := u.ticketMove.Move(ctx, tracker.OrganizationID, parent.ID, ticket.MoveCommand{
			Status:    ticket.StatusBlocked,
			Substatus: string(ticket.StatusBlocked),
			Agentic:   &decomposing,
			Actor:     ticket.Actor{Kind: ticket.ActorBot, Name: string(job.KindDecomposition)},
			Reason:    "decomposition waiting on children",
		}); err != nil {
			return resp, fmt.Errorf("transition parent to Blocked: %w", err)
		}
	}

	// 6. Enqueue one EVALUATION job per child. Each child re-enters the
	//    flow exactly like a freshly-created ticket — the agent re-scores
	//    it, and the apply step branches into DECOMPOSITION/EXECUTION as
	//    usual. The depth gate above stops runaway nesting.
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

// depthOf walks CHILD_OF ancestors of ticketID and returns the number of
// hops to the root (0 = root, 1 = direct child of a decomposed ticket,
// etc.). The walk is bounded by MaxDecompositionDepth+1 so a corrupted
// ancestry cycle cannot loop forever.
func (u *UseCase) depthOf(ctx context.Context, ticketID string) (int, error) {
	cur := ticketID
	for hop := 0; hop <= MaxDecompositionDepth+1; hop++ {
		// ListRelations returns both incoming and outgoing edges. The
		// "Parent" edge for `cur` is a CHILD_OF row where
		// FromTicketID == cur (cur is the child of ToTicketID).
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
	// Past the safety bound — treat as "definitely too deep".
	return MaxDecompositionDepth + 1, nil
}

// enqueueEvaluation writes a minimal EVALUATION job referencing the new
// child by id. Lock key is "project:<id>" so sibling evaluations within
// the same project serialize — matches the convention in
// `usecases/jobs/enqueue` so two projects can run in parallel but two
// children of the same project cannot collide on the eval environment.
func (u *UseCase) enqueueEvaluation(ctx context.Context, parent *ticket.Ticket, childID string) (string, error) {
	req := evalenqueue.JobRequest{Tickets: []string{childID}}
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

// resolveProjectID returns the parent ticket's tracker.project_id, used
// as the per-project lock key on enqueued jobs. Empty (with nil error)
// when the tracker is missing.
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
