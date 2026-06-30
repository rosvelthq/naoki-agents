package postgresql

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"naokiagents/service/core/domain/chat"
)

func (r *Repository) AcquireSendLease(
	ctx context.Context,
	conversationID string,
	accountID string,
	leaseID string,
	timeout time.Duration,
) (chat.LeaseAcquireResult, error) {
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin chat lease acquire: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	var currentSendID sql.NullString
	var currentStartedAt sql.NullTime
	err = tx.QueryRowContext(ctx, `
		SELECT current_send_id, current_send_started_at
		FROM cht_conversations
		WHERE id = $1 AND organization_id = $2 AND created_by = $3
		FOR UPDATE
	`, conversationID, r.org.ID(), accountID).Scan(&currentSendID, &currentStartedAt)
	if err == sql.ErrNoRows {
		return chat.LeaseNotFound, nil
	}
	if err != nil {
		return "", fmt.Errorf("select chat lease: %w", err)
	}

	expired := currentStartedAt.Valid && timeout > 0 && time.Since(currentStartedAt.Time) > timeout
	if currentSendID.Valid && currentStartedAt.Valid && !expired {
		return chat.LeaseBusy, nil
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE cht_conversations
		SET current_send_id = $4,
		    current_send_account_id = $3,
		    current_send_started_at = now()
		WHERE id = $1 AND organization_id = $2 AND created_by = $3
	`, conversationID, r.org.ID(), accountID, leaseID); err != nil {
		return "", fmt.Errorf("update chat lease: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit chat lease acquire: %w", err)
	}
	committed = true
	return chat.LeaseAcquired, nil
}

func (r *Repository) ReleaseSendLease(ctx context.Context, conversationID, leaseID string, markInterrupted bool) error {
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin chat lease release: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	if markInterrupted {
		if _, err := tx.ExecContext(ctx, `
			UPDATE cht_messages
			SET interrupted = true
			WHERE id = (
				SELECT m.id
				FROM cht_messages m
				JOIN cht_conversations c
				  ON c.organization_id = m.organization_id AND c.id = m.conversation_id
				WHERE c.id = $1
				  AND c.organization_id = $2
				  AND c.current_send_id = $3
				  AND m.role = 'assistant'
				ORDER BY m.position DESC
				LIMIT 1
			)
		`, conversationID, r.org.ID(), leaseID); err != nil {
			return fmt.Errorf("mark chat interrupted on release: %w", err)
		}
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE cht_conversations
		SET current_send_id = NULL,
		    current_send_account_id = NULL,
		    current_send_started_at = NULL
		WHERE id = $1 AND organization_id = $2 AND current_send_id = $3
	`, conversationID, r.org.ID(), leaseID); err != nil {
		return fmt.Errorf("clear chat lease: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit chat lease release: %w", err)
	}
	committed = true
	return nil
}
