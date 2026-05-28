package delete

import (
	"context"
	"fmt"
	"naokiagents/service/core/application/interfaces"
	deletebroadcast "naokiagents/service/core/application/usecases/tickets/delete/library"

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

	if err := h.tickets.Delete(ctx, cmd.TicketID); err != nil {
		return Response{}, fmt.Errorf("delete ticket: %w", err)
	}

	_ = h.broadcast.Publish(ctx, deletebroadcast.TicketDeleted{
		Tracker:  tracker.ID,
		TicketID: cmd.TicketID,
	})

	return Response{}, nil
}
