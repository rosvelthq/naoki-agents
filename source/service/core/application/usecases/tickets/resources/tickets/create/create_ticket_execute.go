package create

import (
	"context"
	"fmt"
	createbroadcast "naokiagents/service/core/application/usecases/tickets/resources/tickets/create/library"

	"naokiagents/service/core/domain/ticket"
)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	tracker, err := h.trackers.GetByID(ctx, cmd.TrackerID)
	if err != nil {
		return Response{}, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return Response{}, fmt.Errorf("tracker not found: %s", cmd.TrackerID)
	}

	t, err := ticket.NewTicket(tracker.ID, cmd.Name, cmd.Description)
	if err != nil {
		return Response{}, fmt.Errorf("new ticket: %w", err)
	}
	t.CreatorAccountID = &cmd.AccountID
	if cmd.Priority != nil {
		t.Priority = *cmd.Priority
	}
	if cmd.AssignedAgentID != nil {
		t.AssignedAgentID = cmd.AssignedAgentID
	}

	interactive := cmd.Kind != nil && ticket.Kind(*cmd.Kind) == ticket.KindInteractive
	if interactive {
		// Interactive session tickets always open IN_PROGRESS regardless of any
		// requested status, and carry no pipeline agentic loop.
		t.Kind = ticket.KindInteractive
		t.Status = ticket.StatusInProgress
		t.Substatus = string(ticket.StatusInProgress)
		t.Agentic = nil
	} else if cmd.Status != nil {
		t.Status = ticket.Status(*cmd.Status)
		t.Substatus = string(t.Status)
	}

	if interactive && (h.ticketMembers == nil || h.sessionState == nil) {
		return Response{}, fmt.Errorf("create interactive ticket: session dependencies not wired")
	}

	id, err := h.tickets.Create(ctx, *t)
	if err != nil {
		return Response{}, fmt.Errorf("create ticket: %w", err)
	}

	if t.AssignedAgentID != nil && *t.AssignedAgentID != "" && h.ticketAgents != nil {
		if err := h.ticketAgents.SetAssignment(ctx, id, t.AssignedAgentID); err != nil {
			return Response{}, fmt.Errorf("assign agent to ticket: %w", err)
		}
	}

	var chatThreadID, worklogThreadID string
	if interactive {
		if err := h.ticketMembers.Add(ctx, id, cmd.AccountID); err != nil {
			return Response{}, fmt.Errorf("add session member: %w", err)
		}
		chatThreadID, err = h.tickets.CreateThread(ctx, ticket.Thread{TicketID: id, Type: ticket.ThreadChat})
		if err != nil {
			return Response{}, fmt.Errorf("create chat thread: %w", err)
		}
		worklogThreadID, err = h.tickets.CreateThread(ctx, ticket.Thread{TicketID: id, Type: ticket.ThreadWorklog})
		if err != nil {
			return Response{}, fmt.Errorf("create worklog thread: %w", err)
		}
		if err := h.sessionState.Ensure(ctx, id, chatThreadID, worklogThreadID); err != nil {
			return Response{}, fmt.Errorf("ensure session state: %w", err)
		}
	}

	_ = h.broadcast.Publish(ctx, createbroadcast.TicketCreated{
		Tracker:  tracker.ID,
		TicketID: id,
	})

	return Response{
		ID:              id,
		Name:            t.Name,
		Description:     t.Description,
		Status:          string(t.Status),
		Substatus:       t.Substatus,
		Agentic:         t.Agentic,
		Priority:        t.Priority,
		Confidence:      t.Confidence,
		Effort:          t.Effort,
		Kind:            string(t.Kind),
		ChatThreadID:    chatThreadID,
		WorklogThreadID: worklogThreadID,
	}, nil
}
