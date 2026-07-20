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
		SELECT m.id, m.organization_id, m.thread_id, m.position, m.chat_role, m.account_id,
		       m.chat_content, m.created_at, m.interrupted
		FROM thr_messages m
		JOIN thr_threads t
		  ON t.organization_id = m.organization_id AND t.id = m.thread_id
		WHERE m.organization_id = $1 AND m.thread_id = $2 AND m.position > $3
		  AND t.type = 'ASSISTANT'
		ORDER BY m.position ASC
		LIMIT $4
	`, r.org.ID(), conversationID, cursor, limit)
	if err != nil {
		return nil, fmt.Errorf("list assistant messages: %w", err)
	}
	defer rows.Close()

	var out []chat.Message
	for rows.Next() {
		msg, err := scanMessage(rows)
		if err != nil {
			return nil, fmt.Errorf("scan assistant message: %w", err)
		}
		out = append(out, msg)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate assistant messages: %w", err)
	}
	return out, nil
}
