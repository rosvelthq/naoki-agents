package create

import (
	"context"
	"fmt"

	createbroadcast "naokiagents/service/core/application/usecases/tickets/resources/tickets/create/library"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/orgagents"
	"naokiagents/service/core/application/library/ticketthreads"
	"naokiagents/service/core/domain/billing"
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
	if cmd.AssignedAgentID != nil && *cmd.AssignedAgentID != "" {
		resolved, err := orgagents.ResolveAssignmentID(ctx, h.orgAgents, *cmd.AssignedAgentID)
		if err != nil {
			return Response{}, fmt.Errorf("resolve assigned agent: %w", err)
		}
		t.AssignedAgentID = &resolved
	}
	if cmd.Status != nil {
		t.Status = ticket.Status(*cmd.Status)
		t.Substatus = string(t.Status)
	}

	if t.Status != ticket.StatusCancelled {
		if err := h.entitlements.Check(ctx, interfaces.EntitlementCheck{
			OrganizationID: tracker.OrganizationID,
			Feature:        billing.FeatureTickets,
			Requested:      1,
		}); err != nil {
			return Response{}, err
		}
	}

	id, err := h.tickets.Create(ctx, *t)
	if err != nil {
		return Response{}, fmt.Errorf("create ticket: %w", err)
	}

	if err := ticketthreads.EnsureDefaults(ctx, h.tickets, id); err != nil {
		_ = h.tickets.Delete(ctx, id)
		return Response{}, fmt.Errorf("ensure ticket threads: %w", err)
	}

	// Whoever creates a ticket owns it until someone reassigns it.
	if cmd.AccountID != "" {
		if err := h.members.Add(ctx, id, cmd.AccountID); err != nil {
			_ = h.tickets.Delete(ctx, id)
			return Response{}, fmt.Errorf("assign creator: %w", err)
		}
	}

	if t.AssignedAgentID != nil && *t.AssignedAgentID != "" && h.ticketAgents != nil {
		if err := h.ticketAgents.SetAssignment(ctx, id, t.AssignedAgentID); err != nil {
			return Response{}, fmt.Errorf("assign agent to ticket: %w", err)
		}
	}

	_ = h.broadcast.Publish(ctx, createbroadcast.TicketCreated{
		Tracker:  tracker.ID,
		TicketID: id,
	})

	return Response{
		ID:          id,
		Name:        t.Name,
		Description: t.Description,
		Status:      string(t.Status),
		Substatus:   t.Substatus,
		Agentic:     t.Agentic,
		Priority:    t.Priority,
		Confidence:  t.Confidence,
		Effort:      t.Effort,
	}, nil
}
