package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/chat"
)

func (r *Repository) GetMessage(ctx context.Context, conversationID, messageID string) (chat.Message, error) {
	msg, err := scanMessage(r.pg.Conn(ctx).QueryRowContext(ctx, `
		SELECT m.id, m.organization_id, m.thread_id, m.position, m.chat_role, m.account_id,
		       m.chat_content, m.created_at, m.interrupted
		FROM thr_messages m
		JOIN thr_threads t
		  ON t.organization_id = m.organization_id AND t.id = m.thread_id
		WHERE m.organization_id = $1 AND m.thread_id = $2 AND m.id = $3
		  AND t.type = 'ASSISTANT'
	`, r.org.ID(), conversationID, messageID))
	if err := mapNoRows(err); err != nil {
		if err == chat.ErrNotFound {
			return chat.Message{}, err
		}
		return chat.Message{}, fmt.Errorf("get assistant message: %w", err)
	}
	return msg, nil
}
