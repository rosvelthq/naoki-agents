package apply

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	processevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/process"
	broadcastutil "naokiagents/service/core/application/utilities/broadcast"
	"naokiagents/service/core/domain/agent"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketdecomposition"
	"naokiagents/service/core/domain/ticketevent"
	"naokiagents/service/core/ports/output"
)

// MaxDecompositionDepth caps how many ancestor decompositions a ticket
// may have. With cap=2 the chain root → children → grandchildren is
// allowed, but a decomposition whose parent is itself a grandchild is
// refused — past two levels suggests the agent is not converging on a
// concrete plan. Open question 1 (.context/plan/IP-184/22-flow-workers/13).
const MaxDecompositionDepth = 2

// DepthExceededNote is the value written to ticket_decompositions.reasoning
// (and surfaced on Response.DepthExceeded) when a decomposition is
// refused for crossing MaxDecompositionDepth.
const DepthExceededNote = "decomposition_depth_exceeded"

// Config tunes the use case. Reserved for future knobs (e.g.
// per-tracker depth overrides); zero value is the production default.
type Config struct{}

// UseCase orchestrates the writes described in the package doc.
type UseCase struct {
	tickets   output.TicketRepository
	trackers  output.TicketTrackerRepository
	links     output.VCSRepositoryLinkRepository
	events    output.TicketEventRepository
	queue      output.JobQueue
	broadcast  interfaces.BroadcastService
	ticketMove      ticketmove.TicketMoveService
	cfg        Config
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	events output.TicketEventRepository,
	queue output.JobQueue,
	broadcast interfaces.BroadcastService,
	ticketMove      ticketmove.TicketMoveService,
	cfg Config,
) *UseCase {
	return &UseCase{
		tickets:    tickets,
		trackers:   trackers,
		links:      links,
		events:     events,
		queue:      queue,
		broadcast:  broadcast,
		ticketMove:      ticketMove,
		cfg:        cfg,
	}
}

// appendDecomposition writes a DECOMPOSED row to tkt_events with the
// ticketdecomposition.Attempt as JSON payload, returning the new event id.
func (u *UseCase) appendDecomposition(ctx context.Context, parentID string, att ticketdecomposition.Attempt, status ticketevent.Status) (string, error) {
	payload, err := json.Marshal(att)
	if err != nil {
		return "", fmt.Errorf("marshal decomposition payload: %w", err)
	}
	return u.events.Append(ctx, ticketevent.Event{
		TicketID: parentID,
		Kind:     ticketevent.KindDecomposed,
		Status:   status,
		Payload:  payload,
	})
}

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	var resp Response

	if cmd.JobID == "" {
		return resp, fmt.Errorf("applydecomposition: JobID is required")
	}
	if cmd.Result.ParentID == "" {
		return resp, fmt.Errorf("applydecomposition: result.ParentID is required")
	}
	if len(cmd.Result.Children) == 0 {
		return resp, fmt.Errorf("applydecomposition: result has no children")
	}

	_ = u.broadcast.Publish(ctx, broadcastutil.TicketJobUpdate{
		TicketIDs: []string{cmd.Result.ParentID}, JobID: cmd.JobID, JobKind: string(job.KindDecomposition),
		Action: broadcastutil.ActionApplyingResults,
	})

	parent, err := u.tickets.GetByID(ctx, cmd.Result.ParentID)
	if err != nil {
		return resp, fmt.Errorf("get parent ticket %s: %w", cmd.Result.ParentID, err)
	}
	if parent == nil {
		return resp, fmt.Errorf("parent ticket not found: %s", cmd.Result.ParentID)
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
		decID, derr := u.appendDecomposition(ctx, parent.ID, ticketdecomposition.Attempt{
			ParentTicketID: parent.ID,
			JobID:          cmd.JobID,
			Summary:        cmd.Result.Summary,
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

	// 2. Create child tickets, inheriting tracker_id, assigned_agent_id,
	//    priority from the parent. Status starts at TODO so the
	//    follow-up EVALUATION job's worker rule (workable = TODO+Naoki)
	//    matches immediately.
	childIDs := make([]string, 0, len(cmd.Result.Children))
	for i, c := range cmd.Result.Children {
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
		if u.ticketMove != nil && child.AssignedAgentID != nil && *child.AssignedAgentID == agent.FullstackAgentID {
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
	decID, err := u.appendDecomposition(ctx, parent.ID, ticketdecomposition.Attempt{
		ParentTicketID: parent.ID,
		JobID:          cmd.JobID,
		Summary:        cmd.Result.Summary,
		Reasoning:      cmd.Result.Reasoning,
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
	payloadBytes, err := json.Marshal(processevaluation.Payload{
		Tickets: []string{childID},
	})
	if err != nil {
		return "", fmt.Errorf("marshal evaluation payload: %w", err)
	}
	idem := fmt.Sprintf("ticket:%s:%s", childID, strings.ToLower(string(job.KindEvaluation)))
	j, err := job.New(job.KindEvaluation, payloadBytes, idem)
	if err != nil {
		return "", fmt.Errorf("construct evaluation job: %w", err)
	}
	if projectID, err := u.resolveProjectID(ctx, parent); err != nil {
		return "", err
	} else if projectID != "" {
		j.LockKey = "project:" + projectID
	}
	stored, err := u.queue.Enqueue(ctx, *j)
	if err != nil {
		return "", fmt.Errorf("enqueue evaluation: %w", err)
	}
	return stored.ID, nil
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
