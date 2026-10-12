package enqueue

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	sessionlib "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/library"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/input"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if strings.TrimSpace(cmd.Content) == "" && len(cmd.AttachmentIDs) == 0 {
		return Response{}, fmt.Errorf("%w: content or attachments required", ticket.ErrInvalidSession)
	}

	requested, err := u.policyModel(ctx, cmd.Model)
	if err != nil {
		return Response{}, err
	}
	model, err := sessionlib.ResolveModel(requested, u.defaultModel)
	if err != nil {
		return Response{}, fmt.Errorf("%w: %v", ticket.ErrInvalidSession, err)
	}
	if err := checkWithinQuota(ctx, u.entitlements); err != nil {
		return Response{}, err
	}

	tk, state, err := sessionlib.EnsureSession(ctx, u.tickets, u.sessionState, cmd.TicketID)
	if err != nil {
		return Response{}, err
	}
	if err := u.ticketMembers.Add(ctx, cmd.TicketID, cmd.AccountID); err != nil {
		return Response{}, fmt.Errorf("add session member: %w", err)
	}

	delivery := ticket.SessionInboundAfterTurn

	var validated []interfaces.ValidatedAttachment
	if u.attachments != nil && len(cmd.AttachmentIDs) > 0 {
		validated, err = u.attachments.ValidatePending(ctx, tk.OrganizationID, *state.ChatThreadID, cmd.AccountID, cmd.AttachmentIDs)
		if err != nil {
			return Response{}, err
		}
	}

	text := strings.TrimSpace(cmd.Content)
	userMsg, err := sessionlib.EncodeUserProse(text)
	if err != nil {
		return Response{}, err
	}
	userMsg.ThreadID = *state.ChatThreadID
	userMsg.AccountID = &cmd.AccountID
	userMsg.DeferPublish = true
	create := func(c context.Context) (string, error) {
		msgID, at, err := u.tickets.CreateMessage(c, userMsg)
		if err != nil {
			return "", err
		}
		userMsg.ID = msgID
		userMsg.CreatedAt = at
		return msgID, nil
	}
	var messageID string
	if u.attachments != nil && len(validated) > 0 {
		messageID, err = u.attachments.CreateLinked(ctx, tk.OrganizationID, validated, create)
	} else {
		messageID, err = create(ctx)
	}
	if err != nil {
		return Response{}, err
	}
	if userMsg.ID == "" {
		userMsg.ID = messageID
	}

	row, err := u.sessionState.EnqueueInbound(ctx, ticket.SessionInboundEnqueue{
		TicketID:      cmd.TicketID,
		AccountID:     cmd.AccountID,
		Delivery:      delivery,
		Content:       text,
		Model:         model,
		AttachmentIDs: cmd.AttachmentIDs,
		MessageID:     messageID,
	})
	if err != nil {
		if delErr := u.tickets.DeleteUserMessage(ctx, messageID); delErr != nil {
			return Response{}, fmt.Errorf("enqueue inbound: %w (rollback message: %v)", err, delErr)
		}
		return Response{}, err
	}
	sessionlib.PublishSessionMessage(ctx, u.broadcast, tk.ID, userMsg)

	return Response{
		InboundID: row.ID,
		MessageID: messageID,
		Delivery:  string(delivery),
	}, nil
}

func checkWithinQuota(ctx context.Context, entitlements interfaces.EntitlementsService) error {
	if entitlements == nil {
		return nil
	}
	orgID := input.OrganizationIDFromContext(ctx)
	if orgID == "" {
		return nil
	}
	return entitlements.CheckWithinQuota(ctx, orgID)
}
