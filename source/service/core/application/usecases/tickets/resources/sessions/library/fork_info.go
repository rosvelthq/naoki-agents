// Package library contains shared session-resource read helpers.
package library

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

type ForkInfo struct {
	TicketID string
	Name     string
	TurnID   string
}

func LookupFork(ctx context.Context, tickets output.TicketRepository, ticketID string) (*ForkInfo, error) {
	relations, _, err := tickets.ListRelations(ctx, ticketID, 0, 0)
	if err != nil {
		return nil, fmt.Errorf("list session relations: %w", err)
	}
	for _, relation := range relations {
		if relation.Type != ticket.RelationForkedFrom || relation.FromTicketID != ticketID {
			continue
		}
		origin, err := tickets.GetByID(ctx, relation.ToTicketID)
		if err != nil {
			return nil, fmt.Errorf("get fork origin: %w", err)
		}
		if origin == nil {
			return nil, nil
		}
		return &ForkInfo{TicketID: origin.ID, Name: origin.Name, TurnID: relation.TurnID}, nil
	}
	return nil, nil
}
