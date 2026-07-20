package list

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

	threads, total, err := h.tickets.ListThreads(ctx, cmd.TicketID, cmd.Offset, cmd.Limit)
	if err != nil {
		return Response{}, fmt.Errorf("list threads: %w", err)
	}
	out := make([]ThreadItem, len(threads))
	for i, t := range threads {
		members, err := h.tickets.ListThreadMemberAccountIDs(ctx, t.ID)
		if err != nil {
			return Response{}, fmt.Errorf("list thread members: %w", err)
		}
		out[i] = ThreadItem{
			ID:              t.ID,
			Type:            string(t.Type),
			Name:            t.Name,
			AssignedAgentID: t.AssignedAgentID,
			MemberIDs:       members,
		}
	}
	return Response{Items: out, Total: total}, nil
}
