package list

import (
	"context"
	"fmt"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	convs, err := u.chats.ListConversations(ctx, cmd.OrganizationID, cmd.AccountID, cmd.Archived)
	if err != nil {
		return Response{}, fmt.Errorf("list chat conversations: %w", err)
	}
	items := make([]ConversationItem, len(convs))
	for i, conv := range convs {
		items[i] = ConversationItem{
			ID:         conv.ID,
			Title:      conv.Title,
			CreatedAt:  conv.CreatedAt,
			UpdatedAt:  conv.UpdatedAt,
			ArchivedAt: conv.ArchivedAt,
		}
	}
	return Response{Items: items}, nil
}
