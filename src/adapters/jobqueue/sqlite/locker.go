package sqlite

import (
	"context"
	"fmt"
	"time"
)

// Heartbeat updates the lock timestamp for a running job to prevent stale detection.
func (r *Repository) Heartbeat(ctx context.Context, jobID, workerID string) error {
	res, err := r.db.ExecContext(ctx, `
		UPDATE jobs SET locked_by = ?, locked_at = datetime('now')
		WHERE id = ? AND status = 'running'`,
		workerID, jobID,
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
// Returns the number of reclaimed jobs.
func (r *Repository) ReclaimStale(ctx context.Context, threshold time.Duration) (int, error) {
	// Use the same format as SQLite's datetime('now') so string comparison is correct.
	cutoff := time.Now().UTC().Add(-threshold).Format("2006-01-02 15:04:05")
	res, err := r.db.ExecContext(ctx, `
		UPDATE jobs SET status = 'pending', locked_by = NULL, locked_at = NULL, started_at = NULL
		WHERE status = 'running' AND locked_at IS NOT NULL AND locked_at < ?`,
		cutoff,
	)
	if err != nil {
		return 0, fmt.Errorf("reclaim stale: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}
