package unassign

import (
	"context"
	"fmt"

	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/domain/ticket"
)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.AccountID == "" {
		return Response{}, fmt.Errorf("accountID is required")
	}

	t, err := h.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return Response{}, fmt.Errorf("%w: %s", ticket.ErrNotFound, cmd.TicketID)
	}

	if err := h.ticketMembers.Remove(ctx, cmd.TicketID, cmd.AccountID); err != nil {
		return Response{}, fmt.Errorf("remove ticket member: %w", err)
	}

	if h.broadcast != nil {
		_ = h.broadcast.Publish(ctx, broadcastutil.TicketMemberChanged{
			Tracker:   t.TicketTrackerID,
			TicketID:  t.ID,
			Action:    "REMOVED",
			AccountID: cmd.AccountID,
		})
	}

	ids, err := h.ticketMembers.ListAccountIDsByTicketID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("list ticket members: %w", err)
	}

	return Response{TicketID: t.ID, AccountIDs: ids}, nil
}
