package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/chat"
	"naokiagents/services/conversations"
)

func (r *Repository) GetConversation(ctx context.Context, id string) (chat.Conversation, error) {
	conv, err := r.conversations.GetThread(ctx, conversations.GetThread{OrganizationID: r.org.ID(), ThreadID: id})
	if err != nil {
		return chat.Conversation{}, fmt.Errorf("get assistant thread: %w", mapConversationError(err))
	}
	if conv.Type != conversations.ThreadAssistant {
		return chat.Conversation{}, chat.ErrNotFound
	}
	return legacyConversation(conv), nil
}
