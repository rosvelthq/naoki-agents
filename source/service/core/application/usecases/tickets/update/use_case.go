package update

import (
	"context"
	"fmt"
	"naokiagents/service/core/application/interfaces"
	"time"

	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	trackers     output.TicketTrackerRepository
	tickets      output.TicketRepository
	ticketAgents output.TicketAgentRepository
	orgAgents    output.OrgAgentRepository
	ticketMove   ticketmove.TicketMoveService
	txMgr        output.TxManager
}

func NewUseCase(
	trackers output.TicketTrackerRepository,
	tickets output.TicketRepository,
	ticketAgents output.TicketAgentRepository,
	orgAgents output.OrgAgentRepository,
	ticketMove ticketmove.TicketMoveService,
	txMgr output.TxManager,
) *UseCase {
	return &UseCase{
		trackers: trackers, tickets: tickets, ticketAgents: ticketAgents,
		orgAgents: orgAgents, ticketMove: ticketMove, txMgr: txMgr,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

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
	if tracker == nil || tracker.OrganizationID != cmd.OrganizationID {
		return Response{}, fmt.Errorf("%w: %s", ticket.ErrNotFound, cmd.TicketID)
	}

	agentAssignChanged := false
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
	if cmd.AssignedAgentID != nil {
		next := *cmd.AssignedAgentID
		switch {
		case next == "" && t.AssignedAgentID != nil:
			nextAgentID = nil
			t.AssignedAgentID = nil
			changed = true
			agentAssignChanged = true
		case next != "" && (t.AssignedAgentID == nil || *t.AssignedAgentID != next):
			ag, err := h.orgAgents.GetByID(ctx, cmd.OrganizationID, next)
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
			if err := h.ticketAgents.SetAssignment(writeCtx, cmd.OrganizationID, t.ID, nextAgentID); err != nil {
				return Response{}, fmt.Errorf("set ticket agent: %w", err)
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
		if _, err := h.ticketMove.Move(ctx, cmd.OrganizationID, t.ID, move); err != nil {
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
		Complexity:      t.Complexity,
		AssignedAgentID: t.AssignedAgentID,
	}, nil
}
