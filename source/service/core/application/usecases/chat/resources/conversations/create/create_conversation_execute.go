package create

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/chat"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.OrganizationID == "" || cmd.AccountID == "" {
		return Response{}, fmt.Errorf("%w: organization_id and account_id required", chat.ErrInvalid)
	}
	conv, err := u.chats.CreateConversationWithOwner(ctx, chat.Conversation{
		OrganizationID: cmd.OrganizationID,
		Title:          cmd.Title,
	}, cmd.AccountID)
	if err != nil {
		return Response{}, fmt.Errorf("create chat conversation: %w", err)
	}
	return Response{
		ID:             conv.ID,
		OrganizationID: conv.OrganizationID,
		Title:          conv.Title,
		CreatedBy:      conv.CreatedBy,
		CreatedAt:      conv.CreatedAt,
		UpdatedAt:      conv.UpdatedAt,
	}, nil
}
