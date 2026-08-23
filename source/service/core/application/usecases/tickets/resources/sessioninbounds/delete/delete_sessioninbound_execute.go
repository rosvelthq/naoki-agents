package delete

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
	if cmd.InboundID == "" {
		return Response{}, fmt.Errorf("%w: inbound_id required", ticket.ErrInvalidSession)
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

	row, err := u.sessionState.GetInboundByID(ctx, cmd.InboundID)
	if err != nil {
		return Response{}, err
	}
	if row == nil || row.TicketID != cmd.TicketID {
		return Response{}, ticket.ErrInboundNotFound
	}
	if row.Status != ticket.SessionInboundPending {
		return Response{}, ticket.ErrInboundNotPending
	}

	if err := u.sessionState.CancelInboundPending(ctx, cmd.InboundID); err != nil {
		return Response{}, err
	}
	// Retract must remove the linked USER bubble so N-user / realtime UIs do not
	// keep showing discarded steering input (and so the next turn history omits it).
	if row.MessageID != nil && *row.MessageID != "" {
		if err := u.tickets.DeleteUserMessage(ctx, *row.MessageID); err != nil {
			return Response{}, fmt.Errorf("delete retracted user message: %w", err)
		}
	}

	return Response{}, nil
}

func requireMember(accountID string, memberIDs []string) error {
	for _, id := range memberIDs {
		if id == accountID {
			return nil
		}
	}
	return ticket.ErrNotMember
}
