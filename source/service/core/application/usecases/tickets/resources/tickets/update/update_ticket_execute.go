package update

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/application/library/orgagents"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/ticket"
)

// agentWorkKinds are the jobs an assigned agent does on a ticket. Other jobs
// carry the ticket key too and must outlive the assignment: an environment
// teardown cancelled here would leave the environment running.
var agentWorkKinds = map[job.Kind]bool{
	job.KindEvaluation: true,
	job.KindExecution:  true,
}

// cancelInFlightJobs cancels the open agent work on the ticket. Called when
// the agent assignment is cleared so a running execution does not keep
// working a ticket no agent owns anymore. Cancel is idempotent and skips
// terminal rows, so best-effort iteration is safe.
func (h *UseCase) cancelInFlightJobs(ctx context.Context, ticketID string) error {
	if h.jobs == nil {
		return nil
	}
	jobs, err := h.jobs.ListByKeys(ctx, []string{job.TicketKey(ticketID)}, true)
	if err != nil {
		return fmt.Errorf("list ticket jobs: %w", err)
	}
	for _, j := range jobs {
		if j.Status.IsTerminal() || !agentWorkKinds[j.Kind] {
			continue
		}
		if err := h.jobs.Cancel(ctx, j.ID); err != nil {
			return fmt.Errorf("cancel job %s: %w", j.ID, err)
		}
	}
	return nil
}

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	t, err := h.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return Response{}, fmt.Errorf("%w: %s", ticket.ErrNotFound, cmd.TicketID)
	}

	tracker, err := h.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return Response{}, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return Response{}, fmt.Errorf("%w: %s", ticket.ErrNotFound, cmd.TicketID)
	}

	agentAssignChanged := false
	agentCleared := false
	var nextAgentID *string
	changed := false
	if cmd.Name != nil && *cmd.Name != t.Name {
		t.Name = *cmd.Name
		changed = true
	}
	if cmd.Description != nil && *cmd.Description != t.Description {
		t.Description = *cmd.Description
		changed = true
	}
	if cmd.Priority != nil && *cmd.Priority != t.Priority {
		t.Priority = *cmd.Priority
		changed = true
	}
	switch {
	case cmd.ClearDueDate:
		if t.DueDate != nil {
			t.DueDate = nil
			changed = true
		}
	case cmd.DueDate != nil:
		if t.DueDate == nil || !t.DueDate.Equal(*cmd.DueDate) {
			due := cmd.DueDate.UTC()
			t.DueDate = &due
			changed = true
		}
	}
	if cmd.AssignedAgentID != nil {
		next := *cmd.AssignedAgentID
		if next != "" {
			resolved, err := orgagents.ResolveAssignmentID(ctx, h.orgAgents, next)
			if err != nil {
				return Response{}, fmt.Errorf("resolve assigned agent: %w", err)
			}
			next = resolved
		}
		switch {
		case next == "" && t.AssignedAgentID != nil:
			nextAgentID = nil
			t.AssignedAgentID = nil
			changed = true
			agentAssignChanged = true
			agentCleared = true
		case next != "" && (t.AssignedAgentID == nil || *t.AssignedAgentID != next):
			ag, err := h.orgAgents.GetByID(ctx, next)
			if err != nil {
				return Response{}, fmt.Errorf("get agent: %w", err)
			}
			if ag == nil {
				return Response{}, fmt.Errorf("%w: %s", organization.ErrAgentNotFound, next)
			}
			if ag.Status != organization.AgentStatusActive {
				return Response{}, fmt.Errorf("%w: %s", organization.ErrAgentNotActive, next)
			}
			v := next
			nextAgentID = &v
			t.AssignedAgentID = &v
			changed = true
			agentAssignChanged = true
		}
	}

	writeCtx := ctx
	if changed || agentAssignChanged {
		txCtx, tx, err := h.txMgr.Begin(ctx)
		if err != nil {
			return Response{}, fmt.Errorf("begin tx: %w", err)
		}
		defer tx.Rollback()
		writeCtx = txCtx

		if changed {
			t.UpdatedAt = time.Now()
			if err := h.tickets.Update(writeCtx, *t); err != nil {
				return Response{}, fmt.Errorf("update ticket: %w", err)
			}
		}
		if agentAssignChanged {
			if err := h.ticketAgents.SetAssignment(writeCtx, t.ID, nextAgentID); err != nil {
				return Response{}, fmt.Errorf("set ticket agent: %w", err)
			}
		}
		if agentCleared {
			if err := h.cancelInFlightJobs(writeCtx, t.ID); err != nil {
				return Response{}, err
			}
		}
		if err := tx.Commit(); err != nil {
			return Response{}, fmt.Errorf("commit tx: %w", err)
		}
	}

	if agentAssignChanged && t.Status == ticket.StatusToDo && h.ticketMove != nil {
		move := ticket.MoveCommand{
			Status:    ticket.StatusToDo,
			Substatus: string(ticket.StatusToDo),
			Actor:     ticket.Actor{Kind: ticket.ActorIdentity, Name: "update"},
			Reason:    "assigned agent changed",
		}
		if t.AssignedAgentID != nil {
			queued := ticket.AgenticQueued
			move.Agentic = &queued
		}
		if _, err := h.ticketMove.Move(ctx, t.ID, move); err != nil {
			return Response{}, fmt.Errorf("agentic move: %w", err)
		}
		t, err = h.tickets.GetByID(ctx, cmd.TicketID)
		if err != nil {
			return Response{}, fmt.Errorf("get ticket after agentic move: %w", err)
		}
		if t == nil {
			return Response{}, fmt.Errorf("%w: %s", ticket.ErrNotFound, cmd.TicketID)
		}
	}

	return Response{
		ID:              t.ID,
		Name:            t.Name,
		Description:     t.Description,
		Status:          string(t.Status),
		Substatus:       t.Substatus,
		Agentic:         t.Agentic,
		Priority:        t.Priority,
		Confidence:      t.Confidence,
		Effort:          t.Effort,
		AssignedAgentID: t.AssignedAgentID,
		DueDate:         t.DueDate,
	}, nil
}
