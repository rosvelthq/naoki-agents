package create

import (
	"context"
	"fmt"
	"time"

	messagebroadcast "naokiagents/service/core/application/usecases/tickets/resources/messages/create/library"

	"naokiagents/service/core/domain/ticket"
)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	th, err := h.tickets.GetThreadByID(ctx, cmd.ThreadID)
	if err != nil {
		return Response{}, fmt.Errorf("get thread: %w", err)
	}
	if th == nil {
		return Response{}, fmt.Errorf("thread not found: %s", cmd.ThreadID)
	}

	parentID := normalizeOptionalID(cmd.ParentMessageID)
	if parentID != nil {
		parent, err := h.tickets.GetMessageByID(ctx, *parentID)
		if err != nil {
			return Response{}, fmt.Errorf("get parent message: %w", err)
		}
		if parent == nil {
			return Response{}, ticket.ErrParentMessageNotFound
		}
		// Max depth 1: parent must be top-level (also DB trigger tkt_messages_validate_parent).
		if parent.ParentMessageID != nil && *parent.ParentMessageID != "" {
			return Response{}, ticket.ErrNestedReply
		}
		if parent.ThreadID != cmd.ThreadID {
			return Response{}, ticket.ErrParentThreadMismatch
		}
	}

	msg := ticket.Message{
		ThreadID:        cmd.ThreadID,
		ParentMessageID: parentID,
		AccountID:       &cmd.AccountID,
		Author:          ticket.AuthorUser,
		Kind:            ticket.MessageKindProse,
		Message:         cmd.Message,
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

func normalizeOptionalID(id *string) *string {
	if id == nil || *id == "" {
		return nil
	}
	return id
}
