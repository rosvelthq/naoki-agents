package add

import (
	"context"
	"fmt"
	"naokiagents/service/core/application/interfaces"
	"time"

	"naokiagents/service/core/domain/ticket"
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
	t, err := h.tickets.GetByID(ctx, cmd.FromTicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return Response{}, fmt.Errorf("ticket not found: %s", cmd.FromTicketID)
	}

	trk, err := h.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return Response{}, fmt.Errorf("get tracker: %w", err)
	}
	if trk == nil || trk.OrganizationID != cmd.OrganizationID {
		return Response{}, fmt.Errorf("ticket not found: %s", cmd.FromTicketID)
	}

	rel := ticket.Relation{
		FromTicketID: cmd.FromTicketID,
		ToTicketID:   cmd.ToTicketID,
		Type:         ticket.RelationType(cmd.Type),
	}
	id, err := h.tickets.AddRelation(ctx, rel)
	if err != nil {
		return Response{}, fmt.Errorf("add relation: %w", err)
	}

	resp := &Response{ID: id}

	if rel.Type == ticket.RelationChildOf {
		children, err := h.tickets.ListChildren(ctx, rel.ToTicketID)
		if err != nil {
			return Response{}, fmt.Errorf("list children: %w", err)
		}
		childIDs := make([]string, len(children))
		for i, c := range children {
			childIDs[i] = c.FromTicketID
		}
		resp.DecomposedEvent = &ticket.TicketDecomposed{
			ParentID:   rel.ToTicketID,
			ChildIDs:   childIDs,
			OccurredAt: time.Now(),
		}
	}

	return *resp, nil
}
