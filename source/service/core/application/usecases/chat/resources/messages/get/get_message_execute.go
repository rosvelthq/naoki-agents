package get

import (
	"context"
	"fmt"

	convlib "naokiagents/service/core/application/usecases/chat/resources/conversations/library"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	conv, err := u.chats.GetConversation(ctx, cmd.OrganizationID, cmd.ConversationID)
	if err != nil {
		return Response{}, fmt.Errorf("get chat message: %w", err)
	}
	if err := convlib.RequireOwner(conv, cmd.AccountID); err != nil {
		return Response{}, err
	}

	msg, err := u.chats.GetMessage(ctx, cmd.ConversationID, cmd.MessageID)
	if err != nil {
		return Response{}, fmt.Errorf("get chat message: %w", err)
	}
	return Response{
		ID:          msg.ID,
		Position:    msg.Position,
		Role:        msg.Role,
		AccountID:   msg.AccountID,
		Content:     msg.Content,
		CreatedAt:   msg.CreatedAt,
		Interrupted: msg.Interrupted,
	}, nil
}
