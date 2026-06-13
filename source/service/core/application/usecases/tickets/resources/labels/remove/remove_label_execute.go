package remove

import (
	"context"
	"fmt"
)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	t, err := h.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return Response{}, fmt.Errorf("ticket not found: %s", cmd.TicketID)
	}

	tracker, err := h.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return Response{}, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil || tracker.OrganizationID != cmd.OrganizationID {
		return Response{}, fmt.Errorf("ticket not found: %s", cmd.TicketID)
	}

	if err := h.tickets.RemoveLabel(ctx, cmd.TicketID, cmd.Label); err != nil {
		return Response{}, fmt.Errorf("remove label: %w", err)
	}
	return Response{}, nil
}
