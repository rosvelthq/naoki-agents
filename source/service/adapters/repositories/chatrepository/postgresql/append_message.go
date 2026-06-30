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
		INSERT INTO cht_messages (organization_id, conversation_id, position, role, account_id, content, interrupted)
		SELECT c.organization_id, $2, COALESCE(MAX(m.position), 0) + 1, $3, $4, $5::jsonb, $6
		FROM cht_conversations c
		LEFT JOIN cht_messages m ON m.organization_id = c.organization_id AND m.conversation_id = c.id
		WHERE c.organization_id = $1 AND c.id = $2
		GROUP BY c.organization_id
		RETURNING id, organization_id, conversation_id, position, role, account_id, content, created_at, interrupted
	`, r.org.ID(), msg.ConversationID, msg.Role, nullableString(msg.AccountID), []byte(msg.Content), msg.Interrupted))
	if err != nil {
		return chat.Message{}, fmt.Errorf("append chat message: %w", err)
	}
	return created, nil
}
