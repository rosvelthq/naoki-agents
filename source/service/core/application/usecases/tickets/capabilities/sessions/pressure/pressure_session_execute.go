package pressure

import (
	"context"
	"fmt"

	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	"naokiagents/service/core/domain/ticket"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.AccountID == "" {
		return Response{}, fmt.Errorf("%w: account_id required", ticket.ErrInvalidSession)
	}
	if cmd.TicketID == "" {
		return Response{}, fmt.Errorf("%w: ticket_id required", ticket.ErrInvalidSession)
	}

	mode := cmd.Mode
	if mode == "" {
		mode = ModeNextIteration
	}
	delivery, err := parseMode(mode)
	if err != nil {
		return Response{}, err
	}

	if _, _, err := sessionlib.EnsureSession(ctx, u.tickets, u.sessionState, cmd.TicketID); err != nil {
		return Response{}, err
	}
	memberIDs, err := u.ticketMembers.ListAccountIDsByTicketID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("list session members: %w", err)
	}
	if err := requireMember(cmd.AccountID, memberIDs); err != nil {
		return Response{}, err
	}

	updated, err := u.sessionState.SetPendingInboundDelivery(ctx, cmd.TicketID, delivery)
	if err != nil {
		return Response{}, err
	}

	return Response{Delivery: string(delivery), UpdatedCount: updated}, nil
}

func parseMode(mode Mode) (ticket.SessionInboundDelivery, error) {
	switch mode {
	case ModeAfterTurn:
		return ticket.SessionInboundAfterTurn, nil
	case ModeNextIteration:
		return ticket.SessionInboundNextIteration, nil
	default:
		return "", fmt.Errorf("%w: invalid mode %q", ticket.ErrInvalidSession, mode)
	}
}

func requireMember(accountID string, memberIDs []string) error {
	for _, id := range memberIDs {
		if id == accountID {
			return nil
		}
	}
	return ticket.ErrNotMember
}
