package get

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

	tracker, err := u.trackers.GetByID(ctx, t.TicketTrackerID)
	if err != nil {
		return Response{}, fmt.Errorf("get tracker: %w", err)
	}
	if tracker == nil {
		return Response{}, fmt.Errorf("%w: %s", ticket.ErrNotFound, cmd.TicketID)
	}

	state, err := u.sessionState.GetByTicketID(ctx, t.ID)
	if err != nil {
		return Response{}, fmt.Errorf("get session state: %w", err)
	}
	if state == nil {
		return Response{}, fmt.Errorf("%w: missing session state", ticket.ErrInvalidSession)
	}

	memberIDs, err := u.ticketMembers.ListAccountIDsByTicketID(ctx, t.ID)
	if err != nil {
		return Response{}, fmt.Errorf("list session members: %w", err)
	}
	if err := requireMember(cmd.AccountID, memberIDs); err != nil {
		return Response{}, err
	}

	return Response{
		ID:                t.ID,
		ProjectID:         tracker.ProjectID,
		Name:              t.Name,
		Description:       t.Description,
		Status:            string(t.Status),
		Substatus:         t.Substatus,
		ChatThreadID:      derefString(state.ChatThreadID),
		WorklogThreadID:   derefString(state.WorklogThreadID),
		TurnCount:         state.TurnCount,
		SendInProgress:    state.CurrentSendID != nil && *state.CurrentSendID != "",
		AssignedMemberIDs: memberIDs,
		CreatedAt:         t.CreatedAt,
		UpdatedAt:         t.UpdatedAt,
	}, nil
}

func requireMember(accountID string, memberIDs []string) error {
	for _, id := range memberIDs {
		if id == accountID {
			return nil
		}
	}
	return ticket.ErrNotMember
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
