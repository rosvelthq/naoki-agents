package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/chat"
)

func (r *Repository) UpdateConversation(ctx context.Context, conv chat.Conversation) error {
	res, err := r.pg.Conn(ctx).ExecContext(ctx, `
		UPDATE thr_threads
		SET title = $3,
		    archived_at = $4,
		    updated_at = now()
		WHERE organization_id = $1 AND id = $2 AND type = 'ASSISTANT'
	`, r.org.ID(), conv.ID, nullableString(conv.Title), nullableTime(conv.ArchivedAt))
	if err := rowsAffectedErr(res, err); err != nil {
		if err == chat.ErrNotFound {
			return err
		}
		return fmt.Errorf("update assistant thread: %w", err)
	}
	return nil
}
