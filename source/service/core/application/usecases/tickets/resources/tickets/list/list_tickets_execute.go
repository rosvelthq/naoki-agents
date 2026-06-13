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
	if tracker == nil || tracker.OrganizationID != cmd.OrganizationID {
		return Response{}, fmt.Errorf("tracker not found: %s", cmd.TrackerID)
	}

	items, total, err := h.tickets.ListByTracker(ctx, tracker.ID, cmd.Offset, cmd.Limit)
	if err != nil {
		return Response{}, fmt.Errorf("list tickets: %w", err)
	}

	out := make([]TicketSummary, len(items))
	for i, t := range items {
		out[i] = TicketSummary{
			ID:              t.ID,
			Name:            t.Name,
			Status:          string(t.Status),
			Substatus:       t.Substatus,
			Agentic:         t.Agentic,
			Priority:        t.Priority,
			Confidence:      t.Confidence,
			Complexity:      t.Complexity,
			AssignedAgentID: t.AssignedAgentID,
		}
	}
	return Response{Items: out, Total: total}, nil
}
