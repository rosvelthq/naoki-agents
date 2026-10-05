package postgres

import (
	"context"
	"fmt"

	"github.com/lib/pq"

	"naokiagents/services/jobmachine"
)

// ListByKeys returns the jobs whose keys overlap keys, newest first; only
// QUEUED and RUNNING ones when activeOnly. The queue never reads the payload.
func (r *Queue) ListByKeys(ctx context.Context, keys []string, activeOnly bool) ([]jobmachine.Job, error) {
	if len(keys) == 0 {
		return nil, nil
	}
	const listSQL = `
		SELECT ` + jobColumns + `
		FROM orc_jobs
		WHERE keys && $1::text[]
		  AND (NOT $2 OR status IN ('QUEUED', 'RUNNING'))
		ORDER BY created_at DESC, id DESC`

	rows, err := r.conn(ctx).QueryContext(ctx, listSQL, pq.Array(keys), activeOnly)
	if err != nil {
		return nil, fmt.Errorf("list jobs by keys: %w", err)
	}
	defer rows.Close()

	var out []jobmachine.Job
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list jobs by keys: rows: %w", err)
	}
	return out, nil
}
