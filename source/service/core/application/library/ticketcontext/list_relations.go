package ticketcontext

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/ticket"
)

// ListRelations returns relation rows; peers outside org scope are omitted silently.
func ListRelations(ctx context.Context, r Repos, scope JobScope, ticketID string) ([]RelationRow, error) {
	if _, _, err := ResolveTicket(ctx, r, scope, ticketID); err != nil {
		return nil, err
	}
	rels, _, err := r.Tickets.ListRelations(ctx, ticketID, 0, 200)
	if err != nil {
		return nil, fmt.Errorf("list relations: %w", err)
	}
	grouped := ticket.NewRelations(ticketID, rels)
	var out []RelationRow
	if grouped.Parent != nil {
		if row, ok := peerRow(ctx, r, scope, "PARENT", ticket.RelationChildOf, grouped.Parent.ToTicketID); ok {
			out = append(out, row)
		}
	}
	for _, rel := range grouped.Children {
		if row, ok := peerRow(ctx, r, scope, "CHILD", ticket.RelationChildOf, rel.FromTicketID); ok {
			out = append(out, row)
		}
	}
	for _, rel := range grouped.BlockedBy {
		if row, ok := peerRow(ctx, r, scope, "BLOCKED_BY", ticket.RelationBlockedBy, rel.ToTicketID); ok {
			out = append(out, row)
		}
	}
	for _, rel := range grouped.Blocks {
		if row, ok := peerRow(ctx, r, scope, "BLOCKS", ticket.RelationBlockedBy, rel.FromTicketID); ok {
			out = append(out, row)
		}
	}
	return out, nil
}

func peerRow(ctx context.Context, r Repos, scope JobScope, role string, relType ticket.RelationType, peerID string) (RelationRow, bool) {
	peer, projectID, err := ResolveTicket(ctx, r, scope, peerID)
	if err != nil {
		return RelationRow{}, false
	}
	return RelationRow{
		Role:          role,
		Type:          relType,
		PeerTicketID:  peer.ID,
		PeerName:      peer.Name,
		PeerStatus:    peer.Status,
		PeerProjectID: projectID,
	}, true
}
