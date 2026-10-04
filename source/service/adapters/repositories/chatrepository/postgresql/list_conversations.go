package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/chat"
	"naokiagents/services/conversations"
)

func (r *Repository) ListConversations(ctx context.Context, accountID string, archived bool) ([]chat.Conversation, error) {
	rows, err := r.conversations.ListThreads(ctx, conversations.ListThreads{
		OrganizationID: r.org.ID(), AccountID: accountID, Type: conversations.ThreadAssistant, Archived: archived,
	})
	if err != nil {
		return nil, fmt.Errorf("list assistant threads: %w", mapConversationError(err))
	}
	var out []chat.Conversation
	for _, row := range rows {
		if row.CreatedBy == nil || *row.CreatedBy != accountID {
			continue
		}
		out = append(out, legacyConversation(row))
	}
	return out, nil
}
