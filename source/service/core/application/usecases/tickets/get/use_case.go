package get

import (
	"context"
	"fmt"
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	trackers output.TicketTrackerRepository
	tickets  output.TicketRepository
}

func NewUseCase(trackers output.TicketTrackerRepository, tickets output.TicketRepository) *UseCase {
	return &UseCase{trackers: trackers, tickets: tickets}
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

	return Response{
		ID:              t.ID,
		Name:            t.Name,
		Description:     t.Description,
		Status:          string(t.Status),
		Substatus:       t.Substatus,
		Agentic:         t.Agentic,
		Priority:        t.Priority,
		Confidence:      t.Confidence,
		Complexity:      t.Complexity,
		AssignedAgentID: t.AssignedAgentID,
		DueDate:         t.DueDate,
		CreatedAt:       t.CreatedAt,
		UpdatedAt:       t.UpdatedAt,
	}, nil
}
