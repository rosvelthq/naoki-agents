package get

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

	// Any ticket can back a session: provision one lazily on first read. Reading
	// never joins the caller — membership only changes when they actually send.
	t, state, err := sessionlib.EnsureSession(ctx, u.tickets, u.sessionState, cmd.TicketID)
	if err != nil {
		return Response{}, err
	}

	tracker, err := u.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return Response{}, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return Response{}, fmt.Errorf("%w: %s", ticket.ErrNotFound, cmd.TicketID)
	}

	memberIDs, err := u.ticketMembers.ListAccountIDsByTicketID(ctx, t.ID)
	if err != nil {
		return Response{}, fmt.Errorf("list session members: %w", err)
	}

	return Response{
		ID:                t.ID,
		ProjectID:         tracker.ProjectID,
		Name:              t.Name,
		Description:       t.Description,
		Status:            string(t.Status),
		Substatus:         t.Substatus,
		ChatThreadID:      derefString(state.ChatThreadID),
		TurnCount:         state.TurnCount,
		SendInProgress:    state.CurrentSendID != nil && *state.CurrentSendID != "",
		AssignedMemberIDs: memberIDs,
		CreatedAt:         t.CreatedAt,
		UpdatedAt:         t.UpdatedAt,
	}, nil
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
