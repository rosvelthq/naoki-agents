package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/chat"
)

func (r *Repository) GetConversation(ctx context.Context, orgID, id string) (chat.Conversation, error) {
	conv, err := scanConversation(r.pg.Conn(ctx).QueryRowContext(ctx, `
		SELECT id, organization_id, title, created_by, created_at, updated_at,
		       archived_at, current_send_id, current_send_account_id, current_send_started_at
		FROM cht_conversations
		WHERE organization_id = $1 AND id = $2
	`, orgID, id))
	if err := mapNoRows(err); err != nil {
		if err == chat.ErrNotFound {
			return chat.Conversation{}, err
		}
		return chat.Conversation{}, fmt.Errorf("get chat conversation: %w", err)
	}
	return conv, nil
}
