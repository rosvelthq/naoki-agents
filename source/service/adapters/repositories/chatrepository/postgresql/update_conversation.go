package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/chat"
	"naokiagents/services/conversations"
)

func (r *Repository) UpdateConversation(ctx context.Context, conv chat.Conversation) error {
	archived := conv.ArchivedAt != nil
	updated, err := r.conversations.UpdateThread(ctx, conversations.UpdateThread{
		OrganizationID: r.org.ID(), ThreadID: conv.ID, Title: conv.Title, Archived: &archived,
	})
	if err != nil {
		return fmt.Errorf("update assistant thread: %w", mapConversationError(err))
	}
	if updated.Type != conversations.ThreadAssistant {
		return chat.ErrNotFound
	}
	return nil
}
