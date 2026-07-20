package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) MarkLastAssistantInterrupted(ctx context.Context, conversationID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx, `
		UPDATE thr_messages
		SET interrupted = true
		WHERE id = (
			SELECT id
			FROM thr_messages
			WHERE organization_id = $1 AND thread_id = $2 AND chat_role = 'assistant'
			ORDER BY position DESC
			LIMIT 1
		)
	`, r.org.ID(), conversationID)
	if err != nil {
		return fmt.Errorf("mark last assistant interrupted: %w", err)
	}
	return nil
}
