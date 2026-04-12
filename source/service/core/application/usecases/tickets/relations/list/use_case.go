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

func NewUseCase(trackers output.TicketTrackerRepository, tickets output.TicketRepository) *UseCase {
	return &UseCase{trackers: trackers, tickets: tickets}
}

func (h *UseCase) Execute(ctx context.Context, cmd Command) (*Response, error) {
	t, err := h.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return nil, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return nil, fmt.Errorf("ticket not found: %s", cmd.TicketID)
	}

	tracker, err := h.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return nil, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil || tracker.OrganizationID != cmd.OrganizationID {
		return nil, fmt.Errorf("ticket not found: %s", cmd.TicketID)
	}

	rels, total, err := h.tickets.ListRelations(ctx, cmd.TicketID, cmd.Offset, cmd.Limit)
	if err != nil {
		return nil, fmt.Errorf("list relations: %w", err)
	}
	out := make([]RelationItem, len(rels))
	for i, r := range rels {
		out[i] = RelationItem{
			ID:           r.ID,
			FromTicketID: r.FromTicketID,
			ToTicketID:   r.ToTicketID,
			Type:         string(r.Type),
		}
	}
	return &Response{Items: out, Total: total}, nil
}
