package interrupt

import (
	"context"
	"fmt"

	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	_, state, err := sessionlib.EnsureSession(ctx, u.tickets, u.sessionState, cmd.TicketID)
	if err != nil {
		return Response{}, err
	}
	if err := u.ticketMembers.Add(ctx, cmd.TicketID, cmd.AccountID); err != nil {
		return Response{}, fmt.Errorf("add session member: %w", err)
	}

	interrupted := false
	if u.turnGate != nil {
		interrupted = u.turnGate.Interrupt(cmd.TicketID)
	}
	leaseHeld := state.CurrentSendID != nil

	return Response{Interrupted: interrupted, LeaseHeld: leaseHeld}, nil
}
