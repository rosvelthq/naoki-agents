package transition

import (
	"context"
	"fmt"
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	trackers      output.TicketTrackerRepository
	tickets       output.TicketRepository
	transitionSvc *ticket.TransitionService
}

func NewUseCase(trackers output.TicketTrackerRepository, tickets output.TicketRepository) *UseCase {
	return &UseCase{
		trackers:      trackers,
		tickets:       tickets,
		transitionSvc: ticket.NewTransitionService(newTransitionTicketRepo(tickets)),
	}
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

	next := ticket.Status(cmd.Status)
	result, err := h.transitionSvc.TransitionWithCascade(ctx, cmd.TicketID, next)
	if err != nil {
		return Response{}, fmt.Errorf("transition: %w", err)
	}

	// Re-read the ticket to get the final state after cascades.
	t, err = h.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket after transition: %w", err)
	}

	return Response{
		ID:              t.ID,
		Name:            t.Name,
		Description:     t.Description,
		Status:          string(t.Status),
		Priority:        t.Priority,
		Confidence:      t.Confidence,
		Complexity:      t.Complexity,
		BlockedEvents:   result.BlockedEvents,
		UnblockedEvents: result.UnblockedEvents,
	}, nil
}
