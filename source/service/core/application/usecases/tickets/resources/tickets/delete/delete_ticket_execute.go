package delete

import (
	"context"
	"fmt"
	deletebroadcast "naokiagents/service/core/application/usecases/tickets/resources/tickets/delete/library"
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
	if tracker == nil {
		return Response{}, fmt.Errorf("ticket not found: %s", cmd.TicketID)
	}

	txCtx, tx, err := h.txMgr.Begin(ctx)
	if err != nil {
		return Response{}, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback()

	if err := h.overlays.DeleteByTicket(txCtx, cmd.TicketID); err != nil {
		return Response{}, fmt.Errorf("delete ticket variable overlays: %w", err)
	}
	if err := h.tickets.Delete(txCtx, cmd.TicketID); err != nil {
		return Response{}, fmt.Errorf("delete ticket: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return Response{}, fmt.Errorf("commit tx: %w", err)
	}

	_ = h.broadcast.Publish(ctx, deletebroadcast.TicketDeleted{
		Tracker:  tracker.ID,
		TicketID: cmd.TicketID,
	})

	return Response{}, nil
}
