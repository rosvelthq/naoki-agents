package create

import (
	"context"
	"fmt"
	"strings"
	"time"

	"naokiagents/service/core/application/interfaces"
	messagebroadcast "naokiagents/service/core/application/usecases/tickets/resources/messages/create/library"

	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/input"
)

func (h *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	th, err := h.tickets.GetThreadByID(ctx, cmd.ThreadID)
	if err != nil {
		return Response{}, fmt.Errorf("get thread: %w", err)
	}
	if th == nil {
		return Response{}, fmt.Errorf("thread not found: %s", cmd.ThreadID)
	}
	if th.Type == ticket.ThreadAssistant {
		return Response{}, ticket.ErrAssistantThreadEndpoint
	}
	if !th.Type.AllowsHumanMessageCreate() {
		return Response{}, ticket.ErrHumanMessageNotAllowed
	}

	parentID := normalizeOptionalID(cmd.ParentMessageID)
	if parentID != nil {
		if !th.Type.AllowsReplies() {
			return Response{}, ticket.ErrRepliesNotAllowed
		}
		parent, err := h.tickets.GetMessageByID(ctx, *parentID)
		if err != nil {
			return Response{}, fmt.Errorf("get parent message: %w", err)
		}
		if parent == nil {
			return Response{}, ticket.ErrParentMessageNotFound
		}
		// Max depth 1: parent must be top-level (also DB trigger thr_messages_validate_parent).
		if parent.ParentMessageID != nil && *parent.ParentMessageID != "" {
			return Response{}, ticket.ErrNestedReply
		}
		if parent.ThreadID != cmd.ThreadID {
			return Response{}, ticket.ErrParentThreadMismatch
		}
	}

	if strings.TrimSpace(cmd.Message) == "" && len(cmd.AttachmentIDs) == 0 {
		return Response{}, fmt.Errorf("message or attachments required")
	}

	orgID := input.OrganizationIDFromContext(ctx)
	var validated []interfaces.ValidatedAttachment
	if h.attachments != nil && len(cmd.AttachmentIDs) > 0 {
		var err error
		validated, err = h.attachments.ValidatePending(ctx, orgID, cmd.ThreadID, cmd.AccountID, cmd.AttachmentIDs)
		if err != nil {
			return Response{}, err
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
	if h.attachments != nil && len(validated) > 0 {
		if err := h.attachments.LinkAfterMessage(ctx, orgID, id, validated); err != nil {
			return Response{}, err
		}
	}

	author := string(ticket.AuthorUser)
	if msg.AccountID != nil && *msg.AccountID != "" {
		author = *msg.AccountID
	}
	if th.TicketID != "" {
		_ = h.broadcast.Publish(ctx, messagebroadcast.MessageUpsert{
			TicketID:         th.TicketID,
			ThreadID:         cmd.ThreadID,
			MessageID:        id,
			MessageAuthor:    author,
			MessageContent:   cmd.Message,
			MessageCreatedAt: createdAt.UTC().Format(time.RFC3339),
		})
	}

	return Response{ID: id}, nil
}

func normalizeOptionalID(id *string) *string {
	if id == nil || *id == "" {
		return nil
	}
	return id
}
