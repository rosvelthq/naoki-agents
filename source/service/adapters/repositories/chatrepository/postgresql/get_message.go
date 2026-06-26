package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/chat"
)

func (r *Repository) GetMessage(ctx context.Context, conversationID, messageID string) (chat.Message, error) {
	msg, err := scanMessage(r.pg.Conn(ctx).QueryRowContext(ctx, `
		SELECT id, conversation_id, position, role, account_id, content, created_at, interrupted
		FROM cht_messages
		WHERE conversation_id = $1 AND id = $2
	`, conversationID, messageID))
	if err := mapNoRows(err); err != nil {
		if err == chat.ErrNotFound {
			return chat.Message{}, err
		}
		return chat.Message{}, fmt.Errorf("get chat message: %w", err)
	}
	return msg, nil
}
