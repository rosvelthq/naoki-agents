package create

import (
	"context"
	"fmt"
	"strings"
	"time"

	createbroadcast "naokiagents/service/core/application/usecases/tickets/resources/tickets/create/library"

	"naokiagents/service/core/application/library/ticketthreads"
	"naokiagents/service/core/domain/ticket"
)

const (
	defaultSessionName        = "New session"
	defaultSessionDescription = "Interactive workspace session"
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

	name, description := defaultSessionName, defaultSessionDescription
	if n := strings.TrimSpace(cmd.Name); n != "" {
		name = n
	}
	if d := strings.TrimSpace(cmd.Description); d != "" {
		description = d
	}
	t, err := ticket.NewTicket(tracker.ID, name, description)
	if err != nil {
		return Response{}, fmt.Errorf("new session ticket: %w", err)
	}
	t.Kind = ticket.KindInteractive
	t.Status = ticket.StatusInProgress
	t.Substatus = string(ticket.StatusInProgress)
	t.Agentic = nil
	t.CreatorAccountID = &cmd.AccountID
	t.Purpose = ""
	t.CreatedAt = time.Now()
	t.UpdatedAt = t.CreatedAt

	id, err := u.tickets.Create(ctx, *t)
	if err != nil {
		return Response{}, fmt.Errorf("create session ticket: %w", err)
	}

	if err := u.ticketMembers.Add(ctx, id, cmd.AccountID); err != nil {
		_ = u.tickets.Delete(ctx, id)
		return Response{}, fmt.Errorf("add session member: %w", err)
	}

	if err := ticketthreads.EnsureDefaults(ctx, u.tickets, id); err != nil {
		_ = u.tickets.Delete(ctx, id)
		return Response{}, fmt.Errorf("ensure ticket threads: %w", err)
	}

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
