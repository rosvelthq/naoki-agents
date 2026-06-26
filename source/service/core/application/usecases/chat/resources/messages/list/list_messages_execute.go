package list

import (
	"context"
	"fmt"

	convlib "naokiagents/service/core/application/usecases/chat/resources/conversations/library"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	conv, err := u.chats.GetConversation(ctx, cmd.OrganizationID, cmd.ConversationID)
	if err != nil {
		return Response{}, fmt.Errorf("list chat messages: %w", err)
	}
	if err := convlib.RequireOwner(conv, cmd.AccountID); err != nil {
		return Response{}, err
	}

	msgs, err := u.chats.ListMessages(ctx, cmd.ConversationID, cmd.Cursor, cmd.Limit)
	if err != nil {
		return Response{}, fmt.Errorf("list chat messages: %w", err)
	}
	items := make([]MessageItem, len(msgs))
	for i, msg := range msgs {
		items[i] = MessageItem{
			ID:          msg.ID,
			Position:    msg.Position,
			Role:        msg.Role,
			AccountID:   msg.AccountID,
			Content:     msg.Content,
			CreatedAt:   msg.CreatedAt,
			Interrupted: msg.Interrupted,
		}
	}
	return Response{Items: items}, nil
}
