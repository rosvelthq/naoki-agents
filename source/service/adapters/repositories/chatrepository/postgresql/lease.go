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
		return "", fmt.Errorf("begin assistant lease acquire: %w", err)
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
		FROM thr_threads
		WHERE id = $1 AND organization_id = $2 AND created_by = $3 AND type = 'ASSISTANT'
		FOR UPDATE
	`, conversationID, r.org.ID(), accountID).Scan(&currentSendID, &currentStartedAt)
	if err == sql.ErrNoRows {
		return chat.LeaseNotFound, nil
	}
	if err != nil {
		return "", fmt.Errorf("select assistant lease: %w", err)
	}

	expired := currentStartedAt.Valid && timeout > 0 && time.Since(currentStartedAt.Time) > timeout
	if currentSendID.Valid && currentStartedAt.Valid && !expired {
		return chat.LeaseBusy, nil
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE thr_threads
		SET current_send_id = $4,
		    current_send_account_id = $3,
		    current_send_started_at = now()
		WHERE id = $1 AND organization_id = $2 AND created_by = $3 AND type = 'ASSISTANT'
	`, conversationID, r.org.ID(), accountID, leaseID); err != nil {
		return "", fmt.Errorf("update assistant lease: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit assistant lease acquire: %w", err)
	}
	committed = true
	return chat.LeaseAcquired, nil
}

func (r *Repository) ReleaseSendLease(ctx context.Context, conversationID, leaseID string, markInterrupted bool) error {
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin assistant lease release: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	if markInterrupted {
		if _, err := tx.ExecContext(ctx, `
			UPDATE thr_messages
			SET interrupted = true
			WHERE id = (
				SELECT m.id
				FROM thr_messages m
				JOIN thr_threads t
				  ON t.organization_id = m.organization_id AND t.id = m.thread_id
				WHERE t.id = $1
				  AND t.organization_id = $2
				  AND t.type = 'ASSISTANT'
				  AND t.current_send_id = $3
				  AND m.chat_role = 'assistant'
				ORDER BY m.position DESC
				LIMIT 1
			)
		`, conversationID, r.org.ID(), leaseID); err != nil {
			return fmt.Errorf("mark assistant interrupted on release: %w", err)
		}
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE thr_threads
		SET current_send_id = NULL,
		    current_send_account_id = NULL,
		    current_send_started_at = NULL
		WHERE id = $1 AND organization_id = $2 AND current_send_id = $3 AND type = 'ASSISTANT'
	`, conversationID, r.org.ID(), leaseID); err != nil {
		return fmt.Errorf("clear assistant lease: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit assistant lease release: %w", err)
	}
	committed = true
	return nil
}
