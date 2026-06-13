package list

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

	rels, total, err := h.tickets.ListRelations(ctx, cmd.TicketID, cmd.Offset, cmd.Limit)
	if err != nil {
		return Response{}, fmt.Errorf("list relations: %w", err)
	}
	out := make([]RelationItem, len(rels))
	for i, r := range rels {
		out[i] = RelationItem{
			ID:           r.ID,
			FromTicketID: r.FromTicketID,
			ToTicketID:   r.ToTicketID,
			Type:         string(r.Type),
		}
	}
	return Response{Items: out, Total: total}, nil
}
