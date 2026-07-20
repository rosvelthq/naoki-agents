package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/chat"
)

func (r *Repository) CreateConversationWithOwner(
	ctx context.Context,
	conv chat.Conversation,
	ownerAccountID string,
) (chat.Conversation, error) {
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return chat.Conversation{}, fmt.Errorf("begin chat conversation create: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	created, err := scanConversation(tx.QueryRowContext(ctx, `
		INSERT INTO thr_threads (organization_id, type, title, created_by, created_at, updated_at)
		VALUES ($1, 'ASSISTANT', $2, $3, now(), now())
		RETURNING id, organization_id, title, created_by, created_at, updated_at,
		          archived_at, current_send_id, current_send_account_id, current_send_started_at
	`, r.org.ID(), nullableString(conv.Title), ownerAccountID))
	if err != nil {
		return chat.Conversation{}, fmt.Errorf("insert assistant thread: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO thr_thread_members (organization_id, thread_id, account_id, role)
		VALUES ($1, $2, $3, 'owner')
	`, r.org.ID(), created.ID, ownerAccountID); err != nil {
		return chat.Conversation{}, fmt.Errorf("insert assistant thread owner: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return chat.Conversation{}, fmt.Errorf("commit assistant thread create: %w", err)
	}
	committed = true
	return created, nil
}
