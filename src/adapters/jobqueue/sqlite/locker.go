package sqlite

import (
	"context"
	"fmt"
	"time"
)

// Heartbeat updates the lock timestamp for a running job to prevent stale detection.
func (r *Repository) Heartbeat(ctx context.Context, jobID string) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE jobs SET locked_at = datetime('now')
		WHERE id = ? AND status = 'running'`,
		jobID,
	)
	if err != nil {
		return fmt.Errorf("heartbeat: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("heartbeat: job %s not found or not running", jobID)
	}
	return nil
}

// ReclaimStale resets running jobs whose lock has exceeded the threshold back to pending.
// It also resets orphaned pending jobs that have been sitting in the queue longer
// than the threshold without being picked up (e.g. from a previous crashed run).
// Returns the IDs of reclaimed jobs so callers can cancel in-flight work.
func (r *Repository) ReclaimStale(ctx context.Context, threshold time.Duration) ([]string, error) {
	cutoff := time.Now().UTC().Add(-threshold).Format("2006-01-02 15:04:05")

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("reclaim stale: begin tx: %w", err)
	}
	defer tx.Rollback()

	// Find stale running jobs (lock expired).
	rows, err := tx.QueryContext(ctx, `
		SELECT id FROM jobs
		WHERE status = 'running' AND locked_at IS NOT NULL AND locked_at < ?`,
		cutoff,
	)
	if err != nil {
		return nil, fmt.Errorf("reclaim stale: select: %w", err)
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("reclaim stale: scan: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("reclaim stale: rows: %w", err)
	}

	// Reset stale running jobs.
	if len(ids) > 0 {
		_, err = tx.ExecContext(ctx, `
			UPDATE jobs SET status = 'pending', locked_by = NULL, locked_at = NULL, started_at = NULL
			WHERE status = 'running' AND locked_at IS NOT NULL AND locked_at < ?`,
			cutoff,
		)
		if err != nil {
			return nil, fmt.Errorf("reclaim stale: update running: %w", err)
		}
	}

	// Cancel orphaned pending jobs that were created more than threshold ago
	// but never picked up (e.g. from a previous agent run that crashed).
	// This prevents them from permanently blocking new enqueues via the
	// unique index on issue_id.
	_, err = tx.ExecContext(ctx, `
		UPDATE jobs SET status = 'cancelled', completed_at = datetime('now'), error = 'reclaimed: orphaned pending job'
		WHERE status = 'pending' AND created_at < ?`,
		cutoff,
	)
	if err != nil {
		return nil, fmt.Errorf("reclaim stale: cancel orphaned pending: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("reclaim stale: commit: %w", err)
	}

	return ids, nil
}
