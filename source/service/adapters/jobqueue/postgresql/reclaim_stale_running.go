package postgresql

import (
	"context"
	"fmt"
	"time"
)

// ReclaimStaleRunning requeues RUNNING jobs whose worker heartbeat stopped
// (typically after a process panic). Returns the number of jobs reclaimed.
func (r *Repository) ReclaimStaleRunning(ctx context.Context, staleBefore time.Time, note string) (int, error) {
	conn := r.pg.Conn(ctx)
	rows, err := conn.QueryContext(ctx,
		`SELECT id FROM orc_jobs
		 WHERE status = 'RUNNING' AND last_activity_at < $1`,
		staleBefore,
	)
	if err != nil {
		return 0, fmt.Errorf("list stale running jobs: %w", err)
	}
	defer rows.Close()

	var reclaimed int
	for rows.Next() {
		var jobID string
		if err := rows.Scan(&jobID); err != nil {
			return reclaimed, fmt.Errorf("scan stale running job: %w", err)
		}
		if err := r.Fail(ctx, jobID, note, time.Now()); err != nil {
			return reclaimed, fmt.Errorf("reclaim stale job %s: %w", jobID, err)
		}
		reclaimed++
	}
	if err := rows.Err(); err != nil {
		return reclaimed, fmt.Errorf("list stale running jobs: rows: %w", err)
	}
	return reclaimed, nil
}
