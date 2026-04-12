package list

import (
	"context"
	"fmt"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	trackers output.TicketTrackerRepository
	tickets  output.TicketRepository
}

func NewUseCase(
	trackers output.TicketTrackerRepository,
	tickets output.TicketRepository,
) *UseCase {
	return &UseCase{trackers: trackers, tickets: tickets}
}

func (h *UseCase) Execute(ctx context.Context, cmd Command) (*Response, error) {
	tracker, err := h.trackers.GetByID(ctx, cmd.TrackerID)
	if err != nil {
		return nil, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil || tracker.OrganizationID != cmd.OrganizationID {
		return nil, fmt.Errorf("tracker not found: %s", cmd.TrackerID)
	}

	items, total, err := h.tickets.ListByTracker(ctx, tracker.ID, cmd.Offset, cmd.Limit)
	if err != nil {
		return nil, fmt.Errorf("list tickets: %w", err)
	}

	out := make([]TicketSummary, len(items))
	for i, t := range items {
		out[i] = TicketSummary{
			ID:          t.ID,
			Name:        t.Name,
			Status:      string(t.Status),
			Priority:    t.Priority,
			Confidence:  t.Confidence,
			Complexity:  t.Complexity,
		}
	}
	return &Response{Items: out, Total: total}, nil
}
