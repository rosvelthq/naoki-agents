package list

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/ticketevent"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	t, err := u.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return Response{}, fmt.Errorf("ticket not found: %s", cmd.TicketID)
	}

	tracker, err := u.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return Response{}, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil || tracker.OrganizationID != cmd.OrganizationID {
		return Response{}, fmt.Errorf("ticket not found: %s", cmd.TicketID)
	}

	rows, total, err := u.events.ListByTicket(ctx, cmd.TicketID, cmd.Offset, cmd.Limit)
	if err != nil {
		return Response{}, fmt.Errorf("list ticket events: %w", err)
	}

	out := make([]EventItem, len(rows))
	for i, ev := range rows {
		out[i] = mapEvent(ev)
	}
	return Response{Items: out, Total: total}, nil
}

func mapEvent(ev ticketevent.Event) EventItem {
	item := EventItem{
		ID:        ev.ID,
		TicketID:  ev.TicketID,
		JobID:     ev.JobID,
		Kind:      string(ev.Kind),
		Status:    string(ev.Status),
		Payload:   ev.Payload,
		CreatedAt: ev.CreatedAt,
	}
	return item
}
