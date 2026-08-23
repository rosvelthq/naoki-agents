package update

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
	if cmd.InboundID == "" {
		return Response{}, fmt.Errorf("%w: inbound_id required", ticket.ErrInvalidSession)
	}

	tk, err := u.tickets.GetByID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("get ticket: %w", err)
	}
	if tk == nil {
		return Response{}, fmt.Errorf("%w: %s", ticket.ErrNotFound, cmd.TicketID)
	}

	memberIDs, err := u.ticketMembers.ListAccountIDsByTicketID(ctx, cmd.TicketID)
	if err != nil {
		return Response{}, fmt.Errorf("list session members: %w", err)
	}
	if err := requireMember(cmd.AccountID, memberIDs); err != nil {
		return Response{}, err
	}

	row, err := u.sessionState.GetInboundByID(ctx, cmd.InboundID)
	if err != nil {
		return Response{}, err
	}
	if row == nil || row.TicketID != cmd.TicketID {
		return Response{}, ticket.ErrInboundNotFound
	}
	if row.Status != ticket.SessionInboundPending {
		return Response{}, ticket.ErrInboundNotPending
	}

	updated, err := u.sessionState.UpdateInboundPending(ctx, cmd.InboundID, cmd.Content, cmd.AttachmentIDs)
	if err != nil {
		return Response{}, err
	}
	if row.MessageID != nil && *row.MessageID != "" {
		if err := u.tickets.UpdateUserMessageContent(ctx, *row.MessageID, cmd.Content); err != nil {
			return Response{}, fmt.Errorf("update user message: %w", err)
		}
		if cmd.AttachmentIDs != nil && u.attachments != nil {
			sess, err := u.sessionState.GetByTicketID(ctx, cmd.TicketID)
			if err != nil {
				return Response{}, fmt.Errorf("get session state: %w", err)
			}
			if sess == nil || sess.ChatThreadID == nil || *sess.ChatThreadID == "" {
				return Response{}, fmt.Errorf("%w: session chat thread missing", ticket.ErrInvalidSession)
			}
			if err := u.attachments.ReplaceLinked(ctx, tk.OrganizationID, *sess.ChatThreadID, cmd.AccountID, *row.MessageID, *cmd.AttachmentIDs); err != nil {
				return Response{}, fmt.Errorf("replace inbound attachments: %w", err)
			}
		}
	}

	return Response{
		ID:            updated.ID,
		Content:       updated.Content,
		AttachmentIDs: updated.AttachmentIDs,
		Delivery:      string(updated.Delivery),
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
