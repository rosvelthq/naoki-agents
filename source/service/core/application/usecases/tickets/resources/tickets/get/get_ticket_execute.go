package get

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
	if tracker == nil {
		return Response{}, fmt.Errorf("ticket not found: %s", cmd.TicketID)
	}

	memberIDs, err := h.ticketMembers.ListAccountIDsByTicketID(ctx, t.ID)
	if err != nil {
		return Response{}, fmt.Errorf("list ticket members: %w", err)
	}

	return Response{
		ID:                t.ID,
		Name:              t.Name,
		Description:       t.Description,
		Kind:              string(t.Kind),
		Status:            string(t.Status),
		Substatus:         t.Substatus,
		Agentic:           t.Agentic,
		Priority:          t.Priority,
		Confidence:        t.Confidence,
		Effort:            t.Effort,
		AssignedAgentID:   t.AssignedAgentID,
		AssignedMemberIDs: memberIDs,
		DueDate:           t.DueDate,
		ActiveValueTarget: t.ActiveValueTarget,
		ActiveRunMode:     t.ActiveRunMode,
		Origin:            t.Origin,
		CreatedAt:         t.CreatedAt,
		UpdatedAt:         t.UpdatedAt,
	}, nil
}
