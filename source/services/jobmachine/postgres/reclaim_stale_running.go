package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"naokiagents/services/jobmachine"
)

// ReclaimStaleRunning requeues RUNNING jobs whose worker heartbeat stopped
// (typically after a process panic). Returns the reclaimed jobs for callers
// that need kind-specific cleanup. Each one is failed under the lease it was
// read with, and only if it is still stale: a job whose worker closes it, or
// reports activity, between the listing and the update is left alone.
func (r *Queue) ReclaimStaleRunning(ctx context.Context, staleBefore time.Time, note string) ([]jobmachine.Job, error) {
	conn := r.conn(ctx)
	rows, err := conn.QueryContext(ctx,
		`SELECT id, kind, payload, attempt, max_attempts, lease_id FROM orc_jobs
		 WHERE status = 'RUNNING' AND last_activity_at < $1`,
		staleBefore,
	)
	if err != nil {
		return nil, fmt.Errorf("list stale running jobs: %w", err)
	}
	defer rows.Close()

	var stale []jobmachine.Job
	for rows.Next() {
		var (
			j       jobmachine.Job
			kind    string
			leaseID sql.NullString
		)
		if err := rows.Scan(&j.ID, &kind, &j.Payload, &j.Attempt, &j.MaxAttempts, &leaseID); err != nil {
			return nil, fmt.Errorf("scan stale running job: %w", err)
		}
		j.Kind = jobmachine.Kind(kind)
		j.LeaseID = leaseID.String
		stale = append(stale, j)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list stale running jobs: rows: %w", err)
	}
	_ = rows.Close()

	var reclaimed []jobmachine.Job
	for _, j := range stale {
		lease := jobmachine.Lease{JobID: j.ID, ID: j.LeaseID}
		err := r.closeLease(ctx, "reclaim", failStaleSQL, lease, jobmachine.LogStatusFailed, note, time.Now(), staleBefore)
		if errors.Is(err, jobmachine.ErrLeaseLost) {
			continue
		}
		if err != nil {
			return reclaimed, fmt.Errorf("reclaim stale job %s: %w", j.ID, err)
		}
		reclaimed = append(reclaimed, j)
	}
	return reclaimed, nil
}
