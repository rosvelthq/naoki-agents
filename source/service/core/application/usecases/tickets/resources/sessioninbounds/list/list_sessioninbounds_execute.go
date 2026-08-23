package list

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/ticket"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.AccountID == "" {
		return Response{}, fmt.Errorf("%w: account_id required", ticket.ErrInvalidSession)
	}
	if cmd.TicketID == "" {
		return Response{}, fmt.Errorf("%w: ticket_id required", ticket.ErrInvalidSession)
	}

	tk, err := u.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if tk == nil {
		return Response{}, fmt.Errorf("%w: %s", ticket.ErrNotFound, cmd.TicketID)
	}

	memberIDs, err := u.ticketMembers.ListAccountIDsByTicketID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("list session members: %w", err)
	}
	if err := requireMember(cmd.AccountID, memberIDs); err != nil {
		return Response{}, err
	}

	rows, err := u.sessionState.ListInboundPending(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, err
	}

	items := make([]InboundItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, InboundItem{
			ID:            row.ID,
			AccountID:     row.AccountID,
			Delivery:      string(row.Delivery),
			Content:       row.Content,
			Model:         row.Model,
			AttachmentIDs: row.AttachmentIDs,
			MessageID:     row.MessageID,
			CreatedAt:     row.CreatedAt,
		})
	}
	return Response{Items: items}, nil
}

func requireMember(accountID string, memberIDs []string) error {
	for _, id := range memberIDs {
		if id == accountID {
			return nil
		}
	}
	return ticket.ErrNotMember
}
