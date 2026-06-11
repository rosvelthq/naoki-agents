package create

import (
	"context"
	"fmt"
	"naokiagents/service/core/application/interfaces"
	createbroadcast "naokiagents/service/core/application/usecases/tickets/create/library"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	trackers  output.TicketTrackerRepository
	tickets   output.TicketRepository
	broadcast interfaces.BroadcastService
}

func NewUseCase(
	trackers output.TicketTrackerRepository,
	tickets output.TicketRepository,
	broadcast interfaces.BroadcastService,
) *UseCase {
	return &UseCase{trackers: trackers, tickets: tickets, broadcast: broadcast}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	tracker, err := h.trackers.GetByID(ctx, cmd.TrackerID)
	if err != nil {
		return Response{}, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil || tracker.OrganizationID != cmd.OrganizationID {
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
	if cmd.Status != nil {
		t.Status = ticket.Status(*cmd.Status)
		t.Substatus = string(t.Status)
	}

	id, err := h.tickets.Create(ctx, *t)
	if err != nil {
		return Response{}, fmt.Errorf("create ticket: %w", err)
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
		Complexity:  t.Complexity,
	}, nil
}
