package create

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/application/interfaces"
	messagebroadcast "naokiagents/service/core/application/usecases/tickets/messages/create/helpers"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets   output.TicketRepository
	broadcast interfaces.BroadcastService
}

func NewUseCase(tickets output.TicketRepository, broadcast interfaces.BroadcastService) *UseCase {
	return &UseCase{tickets: tickets, broadcast: broadcast}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	th, err := h.tickets.GetThreadByID(ctx, cmd.ThreadID)
	if err != nil {
		return Response{}, fmt.Errorf("get thread: %w", err)
	}
	if th == nil {
		return Response{}, fmt.Errorf("thread not found: %s", cmd.ThreadID)
	}

	msg := ticket.Message{
		ThreadID:  cmd.ThreadID,
		AccountID: &cmd.AccountID,
		Author:    ticket.AuthorUser,
		Message:   cmd.Message,
	}
	id, createdAt, err := h.tickets.CreateMessage(ctx, msg)
	if err != nil {
		return Response{}, fmt.Errorf("create message: %w", err)
	}

	author := string(ticket.AuthorUser)
	if msg.AccountID != nil && *msg.AccountID != "" {
		author = *msg.AccountID
	}
	_ = h.broadcast.Publish(ctx, messagebroadcast.MessageUpsert{
		TicketID:         th.TicketID,
		ThreadID:         cmd.ThreadID,
		MessageID:        id,
		MessageAuthor:    author,
		MessageContent:   cmd.Message,
		MessageCreatedAt: createdAt.UTC().Format(time.RFC3339),
	})

	return Response{ID: id}, nil
}
