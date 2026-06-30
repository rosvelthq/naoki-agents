package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/chat"
)

func (r *Repository) GetMessage(ctx context.Context, conversationID, messageID string) (chat.Message, error) {
	msg, err := scanMessage(r.pg.Conn(ctx).QueryRowContext(ctx, `
		SELECT id, organization_id, conversation_id, position, role, account_id, content, created_at, interrupted
		FROM cht_messages
		WHERE organization_id = $1 AND conversation_id = $2 AND id = $3
	`, r.org.ID(), conversationID, messageID))
	if err := mapNoRows(err); err != nil {
		if err == chat.ErrNotFound {
			return chat.Message{}, err
		}
		return chat.Message{}, fmt.Errorf("get chat message: %w", err)
	}
	return msg, nil
}
