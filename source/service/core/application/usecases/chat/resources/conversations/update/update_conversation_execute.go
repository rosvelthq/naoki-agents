package update

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/chat"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	conv, err := u.chats.GetConversation(ctx, cmd.OrganizationID, cmd.ConversationID)
	if err != nil {
		return Response{}, fmt.Errorf("get chat conversation for update: %w", err)
	}
	if conv.CreatedBy != cmd.AccountID {
		return Response{}, chat.ErrNotFound
	}
	if err := u.chats.UpdateConversation(ctx, chat.Conversation{
		ID:             cmd.ConversationID,
		OrganizationID: cmd.OrganizationID,
		Title:          cmd.Title,
		ArchivedAt:     conv.ArchivedAt,
	}); err != nil {
		return Response{}, fmt.Errorf("update chat conversation: %w", err)
	}
	return Response{}, nil
}
