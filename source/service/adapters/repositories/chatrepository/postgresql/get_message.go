package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/adapters/repositories/conversationsbridge"
	"naokiagents/service/core/domain/chat"
	"naokiagents/services/conversations"
)

func (r *Repository) GetMessage(ctx context.Context, conversationID, messageID string) (chat.Message, error) {
	row, err := r.conversations.GetMessage(ctx, conversations.GetMessage{
		OrganizationID: r.org.ID(), ThreadID: conversationID, MessageID: messageID,
	})
	if err != nil {
		return chat.Message{}, fmt.Errorf("get assistant message: %w", mapConversationError(err))
	}
	if row.Type == conversations.TypeEvent {
		return chat.Message{}, chat.ErrNotFound
	}
	rows, err := r.publishedRows(ctx, conversationID, 0)
	if err != nil {
		return chat.Message{}, err
	}
	projected, err := conversationsbridge.ChatRows(rows)
	if err != nil {
		return chat.Message{}, fmt.Errorf("get assistant message: %w", err)
	}
	for _, message := range projected {
		if message.ID == messageID {
			return message, nil
		}
	}
	return chat.Message{}, chat.ErrNotFound
}
