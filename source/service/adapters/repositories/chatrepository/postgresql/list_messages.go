package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/adapters/repositories/conversationsbridge"
	"naokiagents/service/core/domain/chat"
	"naokiagents/services/conversations"
)

const (
	defaultMessageLimit = 50
	maxMessageLimit     = 200
	messagePageRows     = 200
)

func (r *Repository) ListMessages(ctx context.Context, conversationID string, cursor int64, limit int) ([]chat.Message, error) {
	if limit <= 0 {
		limit = defaultMessageLimit
	}
	if limit > maxMessageLimit {
		limit = maxMessageLimit
	}
	rows, err := r.publishedRows(ctx, conversationID, cursor)
	if err != nil {
		return nil, err
	}
	projected, err := conversationsbridge.ChatRows(rows)
	if err != nil {
		return nil, fmt.Errorf("list assistant messages: %w", err)
	}
	if len(projected) > limit {
		projected = projected[:limit]
	}
	return projected, nil
}

func (r *Repository) publishedRows(ctx context.Context, threadID string, after int64) ([]conversations.Message, error) {
	var out []conversations.Message
	for {
		page, err := r.conversations.List(ctx, conversations.List{
			OrganizationID: r.org.ID(), ThreadID: threadID, AfterPosition: after, Limit: messagePageRows,
		})
		if err != nil {
			return nil, fmt.Errorf("list assistant messages: %w", mapConversationError(err))
		}
		out = append(out, page.Messages...)
		if page.Next == 0 {
			return out, nil
		}
		after = page.Next
	}
}
