package create

import (
	"context"
	"fmt"
	"strings"

	createbroadcast "naokiagents/service/core/application/usecases/tickets/resources/tickets/create/library"

	sessioncreate "naokiagents/service/core/application/usecases/tickets/resources/sessions/create/library"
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

	trackers, _, err := u.trackers.ListByProject(ctx, cmd.ProjectID, 0, 1)
	if err != nil {
		return Response{}, fmt.Errorf("list trackers: %w", err)
	}
	if len(trackers) == 0 {
		return Response{}, fmt.Errorf("%w: project has no tracker", ticket.ErrInvalidSession)
	}
	tracker := trackers[0]

	name, description := sessioncreate.DefaultName, sessioncreate.DefaultDescription
	if n := strings.TrimSpace(cmd.Name); n != "" {
		name = n
	}
	if d := strings.TrimSpace(cmd.Description); d != "" {
		description = d
	}
	t, err := sessioncreate.CreateTicket(ctx, u.tickets, u.ticketMembers, sessioncreate.Input{
		TrackerID: tracker.ID, AccountID: cmd.AccountID, Name: name, Description: description,
	})
	if err != nil {
		return Response{}, err
	}
	id := t.ID

	chatThreadID, err := u.tickets.CreateThread(ctx, ticket.Thread{
		TicketID: id,
		Type:     ticket.ThreadChat,
	})
	if err != nil {
		_ = u.tickets.Delete(ctx, id)
		return Response{}, fmt.Errorf("create chat thread: %w", err)
	}

	if err := u.sessionState.Ensure(ctx, id, chatThreadID); err != nil {
		_ = u.tickets.Delete(ctx, id)
		return Response{}, fmt.Errorf("ensure session state: %w", err)
	}

	_ = u.broadcast.Publish(ctx, createbroadcast.TicketCreated{
		Tracker:  tracker.ID,
		TicketID: id,
	})

	return Response{
		ID:           id,
		Name:         t.Name,
		Description:  t.Description,
		Status:       string(t.Status),
		Substatus:    t.Substatus,
		ChatThreadID: chatThreadID,
	}, nil
}
