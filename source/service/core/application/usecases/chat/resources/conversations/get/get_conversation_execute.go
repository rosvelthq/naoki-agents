package get

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/chat"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	conv, err := u.chats.GetConversation(ctx, cmd.OrganizationID, cmd.ConversationID)
	if err != nil {
		return Response{}, fmt.Errorf("get chat conversation: %w", err)
	}
	if conv.CreatedBy != cmd.AccountID {
		return Response{}, chat.ErrNotFound
	}
	return Response{
		ID:             conv.ID,
		OrganizationID: conv.OrganizationID,
		Title:          conv.Title,
		CreatedBy:      conv.CreatedBy,
		CreatedAt:      conv.CreatedAt,
		UpdatedAt:      conv.UpdatedAt,
		ArchivedAt:     conv.ArchivedAt,
	}, nil
}
