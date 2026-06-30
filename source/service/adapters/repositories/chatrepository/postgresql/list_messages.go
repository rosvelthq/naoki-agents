package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/chat"
)

const (
	defaultMessageLimit = 50
	maxMessageLimit     = 200
)

func (r *Repository) ListMessages(ctx context.Context, conversationID string, cursor int64, limit int) ([]chat.Message, error) {
	if limit <= 0 {
		limit = defaultMessageLimit
	}
	if limit > maxMessageLimit {
		limit = maxMessageLimit
	}
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, `
		SELECT id, organization_id, conversation_id, position, role, account_id, content, created_at, interrupted
		FROM cht_messages
		WHERE organization_id = $1 AND conversation_id = $2 AND position > $3
		ORDER BY position ASC
		LIMIT $4
	`, r.org.ID(), conversationID, cursor, limit)
	if err != nil {
		return nil, fmt.Errorf("list chat messages: %w", err)
	}
	defer rows.Close()

	var out []chat.Message
	for rows.Next() {
		msg, err := scanMessage(rows)
		if err != nil {
			return nil, fmt.Errorf("scan chat message: %w", err)
		}
		out = append(out, msg)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate chat messages: %w", err)
	}
	return out, nil
}
