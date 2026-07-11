package postgresql

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) AcquireSendLease(
	ctx context.Context,
	ticketID string,
	accountID string,
	leaseID string,
	timeout time.Duration,
) (ticket.SessionLeaseAcquireResult, error) {
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin session lease acquire: %w", err)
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
		FROM tkt_session_state
		WHERE ticket_id = $1 AND organization_id = $2
		FOR UPDATE
	`, ticketID, r.org.ID()).Scan(&currentSendID, &currentStartedAt)
	if err == sql.ErrNoRows {
		return ticket.SessionLeaseNotFound, nil
	}
	if err != nil {
		return "", fmt.Errorf("select session lease: %w", err)
	}

	expired := currentStartedAt.Valid && timeout > 0 && time.Since(currentStartedAt.Time) > timeout
	if currentSendID.Valid && currentStartedAt.Valid && !expired {
		return ticket.SessionLeaseBusy, nil
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE tkt_session_state
		SET current_send_id = $4,
		    current_send_account_id = $3,
		    current_send_started_at = now(),
		    updated_at = now()
		WHERE ticket_id = $1 AND organization_id = $2
	`, ticketID, r.org.ID(), accountID, leaseID); err != nil {
		return "", fmt.Errorf("update session lease: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit session lease acquire: %w", err)
	}
	committed = true
	return ticket.SessionLeaseAcquired, nil
}

func (r *Repository) TouchSendLease(ctx context.Context, ticketID, leaseID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx, `
		UPDATE tkt_session_state
		SET current_send_started_at = now(),
		    updated_at = now()
		WHERE ticket_id = $1 AND organization_id = $2 AND current_send_id = $3
	`, ticketID, r.org.ID(), leaseID)
	if err != nil {
		return fmt.Errorf("touch session lease: %w", err)
	}
	return nil
}

func (r *Repository) ReleaseSendLease(ctx context.Context, ticketID, leaseID string) error {
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin session lease release: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	if _, err := tx.ExecContext(ctx, `
		UPDATE tkt_session_state
		SET current_send_id = NULL,
		    current_send_account_id = NULL,
		    current_send_started_at = NULL,
		    updated_at = now()
		WHERE ticket_id = $1 AND organization_id = $2 AND current_send_id = $3
	`, ticketID, r.org.ID(), leaseID); err != nil {
		return fmt.Errorf("clear session lease: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit session lease release: %w", err)
	}
	committed = true
	return nil
}

// ClearExpiredSendLeases drops send leases whose heartbeat is older than timeout.
// Safe on multi-replica boot: live turns keep TouchSendLease refreshing started_at.
func ClearExpiredSendLeases(ctx context.Context, db *sql.DB, timeout time.Duration) (int64, error) {
	if db == nil {
		return 0, fmt.Errorf("clear expired session send leases: db is nil")
	}
	if timeout <= 0 {
		return 0, nil
	}
	res, err := db.ExecContext(ctx, `
		UPDATE tkt_session_state
		SET current_send_id = NULL,
		    current_send_account_id = NULL,
		    current_send_started_at = NULL,
		    updated_at = now()
		WHERE current_send_id IS NOT NULL
		  AND current_send_started_at IS NOT NULL
		  AND current_send_started_at < now() - ($1::bigint * interval '1 millisecond')
	`, timeout.Milliseconds())
	if err != nil {
		return 0, fmt.Errorf("clear expired session send leases: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}
