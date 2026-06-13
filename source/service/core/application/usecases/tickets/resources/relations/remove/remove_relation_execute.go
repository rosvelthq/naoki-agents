package remove

import (
	"context"
	"fmt"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	rel, err := h.tickets.GetRelationByID(ctx, cmd.RelationID)
	if err != nil {
		return Response{}, fmt.Errorf("get relation: %w", err)
	}
	if rel == nil {
		return Response{}, fmt.Errorf("relation not found: %s", cmd.RelationID)
	}

	fromTicket, err := h.tickets.GetByID(ctx, rel.FromTicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if fromTicket == nil {
		return Response{}, fmt.Errorf("relation not found: %s", cmd.RelationID)
	}

	tracker, err := h.trackers.GetByID(ctx, fromTicket.TicketTrackerID)
	if err != nil {
		return Response{}, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return Response{}, fmt.Errorf("relation not found: %s", cmd.RelationID)
	}

	if err := h.tickets.RemoveRelation(ctx, cmd.RelationID); err != nil {
		return Response{}, fmt.Errorf("remove relation: %w", err)
	}

	_ = h.broadcast.Publish(ctx, broadcastutil.TicketRelationChanged{
		Tracker:      tracker.ID,
		TicketID:     rel.FromTicketID,
		Action:       "REMOVED",
		RelationType: string(rel.Type),
		RelationID:   rel.ID,
		PeerTicketID: rel.ToTicketID,
	})

	return Response{}, nil
}
