package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/chat"
)

func (r *Repository) UpdateConversation(ctx context.Context, conv chat.Conversation) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx, `
		UPDATE cht_conversations
		SET title = $3,
		    archived_at = $4,
		    updated_at = now()
		WHERE id = $1 AND organization_id = $2
	`, conv.ID, conv.OrganizationID, nullableString(conv.Title), nullableTime(conv.ArchivedAt))
	if err := rowsAffectedErr(res, err); err != nil {
		if err == chat.ErrNotFound {
			return err
		}
		return fmt.Errorf("update chat conversation: %w", err)
	}
	return nil
}
