package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/chat"
	"naokiagents/services/conversations"
)

func (r *Repository) CreateConversationWithOwner(
	ctx context.Context,
	conv chat.Conversation,
	ownerAccountID string,
) (chat.Conversation, error) {
	createdBy := ownerAccountID
	created, err := r.conversations.CreateThread(ctx, conversations.CreateThread{
		OrganizationID: r.org.ID(), Type: conversations.ThreadAssistant,
		Title: conv.Title, CreatedBy: &createdBy, Members: []string{ownerAccountID},
	})
	if err != nil {
		return chat.Conversation{}, fmt.Errorf("create assistant thread: %w", mapConversationError(err))
	}
	return legacyConversation(created), nil
}
