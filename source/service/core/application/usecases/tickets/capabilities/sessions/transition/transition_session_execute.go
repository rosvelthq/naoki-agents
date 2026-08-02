package transition

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/application/interfaces"
	transitionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/transition/library"
	"naokiagents/service/core/domain/ticket"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.AccountID == "" {
		return Response{}, fmt.Errorf("%w: account_id required", ticket.ErrInvalidSession)
	}
	if cmd.TicketID == "" {
		return Response{}, fmt.Errorf("%w: ticket_id required", ticket.ErrInvalidSession)
	}
	target := ticket.Status(cmd.Status)
	if cmd.Status == "" {
		return Response{}, fmt.Errorf("%w: status required", ticket.ErrInvalidSession)
	}

	t, err := u.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if t == nil {
		return Response{}, fmt.Errorf("%w: %s", ticket.ErrNotFound, cmd.TicketID)
	}
	if !t.IsInteractive() {
		return Response{}, ticket.ErrNotInteractive
	}

	memberIDs, err := u.ticketMembers.ListAccountIDsByTicketID(ctx, t.ID)
	if err != nil {
		return Response{}, fmt.Errorf("list session members: %w", err)
	}
	if err := requireMember(cmd.AccountID, memberIDs); err != nil {
		return Response{}, err
	}

	if err := ticket.ValidateSessionTransition(t.Status, target); err != nil {
		return Response{}, err
	}

	if err := u.rejectIfSendInProgress(ctx, t.ID); err != nil {
		return Response{}, err
	}

	substatus := string(target)
	if cmd.Substatus != nil && *cmd.Substatus != "" {
		substatus = *cmd.Substatus
	}

	if t.Status == target && t.Substatus == substatus {
		return Response{ID: t.ID, Status: string(t.Status), Substatus: t.Substatus}, nil
	}

	t.Status = target
	t.Substatus = substatus
	t.Agentic = nil
	t.UpdatedAt = time.Now()

	// Tear down before persisting terminal status so a failed teardown does not
	// leave DONE/CANCELLED with a live environment (orphan cost/preview).
	if ticket.IsSessionTerminal(target) {
		if err := u.teardownActiveEnvironment(ctx, t.ID); err != nil {
			return Response{}, err
		}
	}

	if err := u.tickets.Update(ctx, *t); err != nil {
		return Response{}, fmt.Errorf("update session ticket: %w", err)
	}

	u.publishStatusChanged(ctx, t)

	return Response{ID: t.ID, Status: string(t.Status), Substatus: t.Substatus}, nil
}

func (u *UseCase) rejectIfSendInProgress(ctx context.Context, ticketID string) error {
	state, err := u.sessionState.GetByTicketID(ctx, ticketID)
	if err != nil {
		return fmt.Errorf("get session state: %w", err)
	}
	if state == nil || state.CurrentSendID == nil || *state.CurrentSendID == "" {
		return nil
	}
	if state.CurrentSendStartedAt != nil && u.leaseTimeout > 0 &&
		time.Since(*state.CurrentSendStartedAt) > u.leaseTimeout {
		// Expired lease — acquire path would reclaim; allow transition.
		return nil
	}
	return ticket.ErrBusy
}

func (u *UseCase) publishStatusChanged(ctx context.Context, t *ticket.Ticket) {
	if u.broadcast == nil || t == nil {
		return
	}
	_ = u.broadcast.Publish(ctx, transitionlib.TicketStatusChanged{
		Tracker:         t.TicketTrackerID,
		TicketID:        t.ID,
		Status:          string(t.Status),
		SubStatus:       t.Substatus,
		Agentic:         t.Agentic,
		AssignedAgentID: t.AssignedAgentID,
	})
}

// teardownActiveEnvironment hands the removal to the teardown worker. Waiting for the
// provider here would tie a multi-minute infrastructure teardown to this request's
// deadline, and a cancelled transition would leave the environment row alive against
// infrastructure that is already gone.
func (u *UseCase) teardownActiveEnvironment(ctx context.Context, ticketID string) error {
	if u.environments == nil || u.lifecycle == nil {
		return nil
	}
	env, err := u.environments.GetActiveByTicketID(ctx, ticketID)
	if err != nil {
		return fmt.Errorf("get active environment: %w", err)
	}
	if env == nil {
		return nil
	}
	if _, err := u.lifecycle.RequestTeardown(ctx, interfaces.EnvironmentTeardownRequest{
		EnvironmentID: env.ID,
	}); err != nil {
		return fmt.Errorf("request environment teardown: %w", err)
	}
	return nil
}

func requireMember(accountID string, memberIDs []string) error {
	for _, id := range memberIDs {
		if id == accountID {
			return nil
		}
	}
	return ticket.ErrNotMember
}
