package list

import (
	"context"
	"fmt"
)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	tracker, err := h.trackers.GetByID(ctx, cmd.TrackerID)
	if err != nil {
		return Response{}, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return Response{}, fmt.Errorf("tracker not found: %s", cmd.TrackerID)
	}

	items, total, err := h.tickets.ListByTracker(ctx, tracker.ID, cmd.Offset, cmd.Limit)
	if err != nil {
		return Response{}, fmt.Errorf("list tickets: %w", err)
	}

	out := make([]TicketSummary, len(items))
	for i, t := range items {
		memberIDs, err := h.ticketMembers.ListAccountIDsByTicketID(ctx, t.ID)
		if err != nil {
			return Response{}, fmt.Errorf("list ticket members: %w", err)
		}
		out[i] = TicketSummary{
			ID:                t.ID,
			Name:              t.Name,
			Kind:              string(t.Kind),
			Status:            string(t.Status),
			Substatus:         t.Substatus,
			Agentic:           t.Agentic,
			Priority:          t.Priority,
			Confidence:        t.Confidence,
			Effort:            t.Effort,
			AssignedAgentID:   t.AssignedAgentID,
			AssignedMemberIDs: memberIDs,
		}
	}
	return Response{Items: out, Total: total}, nil
}
