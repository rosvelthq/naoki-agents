package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/chat"
)

func (r *Repository) AppendMessage(ctx context.Context, msg chat.Message) (chat.Message, error) {
	if !msg.Role.Valid() {
		return chat.Message{}, fmt.Errorf("%w: invalid message role %q", chat.ErrInvalid, msg.Role)
	}
	created, err := scanMessage(r.pg.Conn(ctx).QueryRowContext(ctx, `
		INSERT INTO cht_messages (conversation_id, position, role, account_id, content, interrupted)
		SELECT $1, COALESCE(MAX(position), 0) + 1, $2, $3, $4::jsonb, $5
		FROM cht_messages
		WHERE conversation_id = $1
		RETURNING id, conversation_id, position, role, account_id, content, created_at, interrupted
	`, msg.ConversationID, msg.Role, nullableString(msg.AccountID), []byte(msg.Content), msg.Interrupted))
	if err != nil {
		return chat.Message{}, fmt.Errorf("append chat message: %w", err)
	}
	return created, nil
}
