package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) MarkLastAssistantInterrupted(ctx context.Context, conversationID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx, `
		UPDATE cht_messages
		SET interrupted = true
		WHERE id = (
			SELECT id
			FROM cht_messages
			WHERE conversation_id = $1 AND role = 'assistant'
			ORDER BY position DESC
			LIMIT 1
		)
	`, conversationID)
	if err != nil {
		return fmt.Errorf("mark last assistant interrupted: %w", err)
	}
	return nil
}
