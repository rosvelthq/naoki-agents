package list

import (
	"context"
	"fmt"

	sessionlib "naokiagents/service/core/application/usecases/tickets/resources/sessions/library"
	"naokiagents/service/core/domain/ticket"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.AccountID == "" {
		return Response{}, fmt.Errorf("%w: account_id required", ticket.ErrInvalidSession)
	}
	if cmd.ProjectID == "" {
		return Response{}, fmt.Errorf("%w: project_id required", ticket.ErrInvalidSession)
	}

	project, err := u.projects.GetByID(ctx, cmd.ProjectID)
	if err != nil {
		return Response{}, fmt.Errorf("get project: %w", err)
	}
	if project == nil {
		return Response{}, fmt.Errorf("%w: project not found", ticket.ErrInvalidSession)
	}

	// Fetch all interactive tickets then filter by membership so pagination
	// totals reflect only sessions the caller may see (ACL = ticket members).
	items, _, err := u.tickets.ListByProjectAndKind(ctx, cmd.ProjectID, ticket.KindInteractive, 0, 0)
	if err != nil {
		return Response{}, fmt.Errorf("list sessions: %w", err)
	}

	visible := make([]SessionSummary, 0, len(items))
	for _, t := range items {
		memberIDs, err := u.ticketMembers.ListAccountIDsByTicketID(ctx, t.ID)
		if err != nil {
			return Response{}, fmt.Errorf("list session members: %w", err)
		}
		if !containsID(memberIDs, cmd.AccountID) {
			continue
		}

		turnCount := 0
		state, err := u.sessionState.GetByTicketID(ctx, t.ID)
		if err != nil {
			return Response{}, fmt.Errorf("get session state: %w", err)
		}
		if state != nil {
			turnCount = state.TurnCount
		}
		forkedFrom, err := sessionlib.LookupFork(ctx, u.tickets, t.ID)
		if err != nil {
			return Response{}, err
		}

		visible = append(visible, SessionSummary{
			ID:                t.ID,
			Name:              t.Name,
			Status:            string(t.Status),
			Substatus:         t.Substatus,
			TurnCount:         turnCount,
			AssignedMemberIDs: memberIDs,
			ForkedFrom:        forkedFrom,
			Origin:            t.Origin,
			UpdatedAt:         t.UpdatedAt,
		})
	}

	total := len(visible)
	offset := cmd.Offset
	if offset < 0 {
		offset = 0
	}
	if offset > total {
		offset = total
	}
	end := total
	if cmd.Limit > 0 && offset+cmd.Limit < end {
		end = offset + cmd.Limit
	}

	return Response{Items: visible[offset:end], Total: total}, nil
}

func containsID(ids []string, want string) bool {
	for _, id := range ids {
		if id == want {
			return true
		}
	}
	return false
}
