package create

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	trackers output.TicketTrackerRepository
	tickets  output.TicketRepository
}

func NewUseCase(trackers output.TicketTrackerRepository, tickets output.TicketRepository) *UseCase {
	return &UseCase{trackers: trackers, tickets: tickets}
}

func (h *UseCase) Execute(ctx context.Context, cmd Command) (*Response, error) {
	t, err := h.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return nil, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return nil, fmt.Errorf("ticket not found: %s", cmd.TicketID)
	}

	trk, err := h.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return nil, fmt.Errorf("get tracker: %w", err)
	}
	if trk == nil || trk.OrganizationID != cmd.OrganizationID {
		return nil, fmt.Errorf("ticket not found: %s", cmd.TicketID)
	}

	thread := ticket.Thread{
		TicketID: cmd.TicketID,
		Type:     ticket.ThreadType(cmd.Type),
	}
	id, err := h.tickets.CreateThread(ctx, thread)
	if err != nil {
		return nil, fmt.Errorf("create thread: %w", err)
	}
	return &Response{ID: id}, nil
}
