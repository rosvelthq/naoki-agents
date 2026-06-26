package archive

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/domain/chat"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	conv, err := u.chats.GetConversation(ctx, cmd.OrganizationID, cmd.ConversationID)
	if err != nil {
		return Response{}, fmt.Errorf("get chat conversation for archive: %w", err)
	}
	if conv.CreatedBy != cmd.AccountID {
		return Response{}, chat.ErrNotFound
	}
	now := time.Now()
	if err := u.chats.UpdateConversation(ctx, chat.Conversation{
		ID:             cmd.ConversationID,
		OrganizationID: cmd.OrganizationID,
		Title:          conv.Title,
		ArchivedAt:     &now,
	}); err != nil {
		return Response{}, fmt.Errorf("archive chat conversation: %w", err)
	}
	return Response{}, nil
}
