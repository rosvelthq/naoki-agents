package postgresql

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/domain/job"
)

// ReclaimStaleRunning requeues RUNNING jobs whose worker heartbeat stopped
// (typically after a process panic). Returns the reclaimed jobs for callers
// that need kind-specific cleanup.
func (r *Repository) ReclaimStaleRunning(ctx context.Context, staleBefore time.Time, note string) ([]job.Job, error) {
	conn := r.pg.Conn(ctx)
	rows, err := conn.QueryContext(ctx,
		`SELECT id, kind, payload, attempt, max_attempts FROM orc_jobs
		 WHERE status = 'RUNNING' AND last_activity_at < $1`,
		staleBefore,
	)
	if err != nil {
		return nil, fmt.Errorf("list stale running jobs: %w", err)
	}
	defer rows.Close()

	var reclaimed []job.Job
	for rows.Next() {
		var (
			j    job.Job
			kind string
		)
		if err := rows.Scan(&j.ID, &kind, &j.Payload, &j.Attempt, &j.MaxAttempts); err != nil {
			return reclaimed, fmt.Errorf("scan stale running job: %w", err)
		}
		j.Kind = job.Kind(kind)
		if err := r.Fail(ctx, j.ID, note, time.Now()); err != nil {
			return reclaimed, fmt.Errorf("reclaim stale job %s: %w", j.ID, err)
		}
		reclaimed = append(reclaimed, j)
	}
	if err := rows.Err(); err != nil {
		return reclaimed, fmt.Errorf("list stale running jobs: rows: %w", err)
	}
	return reclaimed, nil
}
