package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/ports/output"
)

// Redrive requeues a terminal FAILED row. See [output.JobQueue.Redrive]
// for the full contract.
func (r *Repository) Redrive(ctx context.Context, jobID string, resetAttempt bool, incrementRetryCount bool) error {
	const sqlTpl = `
		UPDATE jobs
		SET status      = 'QUEUED',
		    attempt     = CASE WHEN $2 THEN 0 ELSE attempt END,
		    locked_by   = NULL,
		    locked_at   = NULL,
		    completed_at = NULL,
		    retry_after  = NULL,
		    retry_count  = CASE WHEN $3 THEN retry_count + 1 ELSE retry_count END,
		    note        = COALESCE(note, '') || E'\n[redriven at ' || now()::text || ']',
		    updated_at  = now()
		WHERE id = $1 AND status = 'FAILED'`
	res, err := r.pg.Conn(ctx).ExecContext(ctx, sqlTpl, jobID, resetAttempt, incrementRetryCount)
	if err != nil {
		return fmt.Errorf("redrive job: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("redrive job rows affected: %w", err)
	}
	if n == 0 {
		return output.ErrNoJob
	}
	return nil
}

// ListRedriveable returns up to limit job IDs eligible for auto-retry.
// See [output.JobQueue.ListRedriveable] for the full contract.
func (r *Repository) ListRedriveable(ctx context.Context, limit int) ([]string, error) {
	if limit <= 0 {
		limit = 10
	}
	const query = `
		SELECT id FROM jobs
		WHERE status = 'FAILED'
		  AND retry_after IS NOT NULL
		  AND retry_after <= now()
		  AND retry_count < retry_max
		ORDER BY retry_after ASC
		LIMIT $1
		FOR UPDATE SKIP LOCKED`
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, query, limit)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list redriveable jobs: %w", err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan redriveable job id: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
