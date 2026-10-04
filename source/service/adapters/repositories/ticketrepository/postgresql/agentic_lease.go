package postgresql

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"naokiagents/service/core/domain/ticket"
)

func (r *Repository) AcquireAgenticSendLease(
	ctx context.Context,
	threadID string,
	accountID string,
	leaseID string,
	timeout time.Duration,
) (ticket.AgenticLeaseAcquireResult, error) {
	tx, err := r.pg.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", fmt.Errorf("begin agentic lease acquire: %w", err)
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
		SELECT agentic_send_id, agentic_send_started_at
		FROM thr_threads
		WHERE id = $1 AND organization_id = $2
		FOR UPDATE
	`, threadID, r.org.ID()).Scan(&currentSendID, &currentStartedAt)
	if err == sql.ErrNoRows {
		return ticket.AgenticLeaseNotFound, nil
	}
	if err != nil {
		return "", fmt.Errorf("select agentic lease: %w", err)
	}

	expired := currentStartedAt.Valid && timeout > 0 && time.Since(currentStartedAt.Time) > timeout
	if currentSendID.Valid && currentStartedAt.Valid && !expired {
		return ticket.AgenticLeaseBusy, nil
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE thr_threads
		SET agentic_send_id = $3,
		    agentic_send_account_id = $4,
		    agentic_send_started_at = now()
		WHERE id = $1 AND organization_id = $2
	`, threadID, r.org.ID(), leaseID, accountID); err != nil {
		return "", fmt.Errorf("update agentic lease: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit agentic lease acquire: %w", err)
	}
	committed = true
	return ticket.AgenticLeaseAcquired, nil
}

func (r *Repository) TouchAgenticSendLease(ctx context.Context, threadID, leaseID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx, `
		UPDATE thr_threads
		SET agentic_send_started_at = now()
		WHERE id = $1 AND organization_id = $2 AND agentic_send_id = $3
	`, threadID, r.org.ID(), leaseID)
	if err != nil {
		return fmt.Errorf("touch agentic lease: %w", err)
	}
	return nil
}

func (r *Repository) ReleaseAgenticSendLease(ctx context.Context, threadID, leaseID string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx, `
		UPDATE thr_threads
		SET agentic_send_id = NULL,
		    agentic_send_account_id = NULL,
		    agentic_send_started_at = NULL
		WHERE id = $1 AND organization_id = $2 AND agentic_send_id = $3
	`, threadID, r.org.ID(), leaseID)
	if err != nil {
		return fmt.Errorf("release agentic lease: %w", err)
	}
	return nil
}

// ClearExpiredAgenticSendLeases drops agentic leases whose heartbeat is older than timeout.
func ClearExpiredAgenticSendLeases(ctx context.Context, db *sql.DB, timeout time.Duration) (int64, error) {
	if db == nil {
		return 0, fmt.Errorf("clear expired agentic send leases: db is nil")
	}
	if timeout <= 0 {
		return 0, nil
	}
	res, err := db.ExecContext(ctx, `
		UPDATE thr_threads
		SET agentic_send_id = NULL,
		    agentic_send_account_id = NULL,
		    agentic_send_started_at = NULL
		WHERE agentic_send_id IS NOT NULL
		  AND agentic_send_started_at IS NOT NULL
		  AND agentic_send_started_at < now() - ($1::bigint * interval '1 millisecond')
	`, timeout.Milliseconds())
	if err != nil {
		return 0, fmt.Errorf("clear expired agentic send leases: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}
