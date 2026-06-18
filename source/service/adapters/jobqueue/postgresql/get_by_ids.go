package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/job"
)

// GetByIDs returns jobs keyed by ID. Missing IDs are omitted.
func (r *Repository) GetByIDs(ctx context.Context, jobIDs []string) (map[string]*job.Job, error) {
	if len(jobIDs) == 0 {
		return map[string]*job.Job{}, nil
	}
	inClause, args := uuidINPlaceholders(jobIDs)
	query := fmt.Sprintf(`SELECT %s FROM orc_jobs WHERE id IN (%s)`, jobColumns, inClause)
	rows, err := r.pg.Conn(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("get jobs by ids: %w", err)
	}
	defer rows.Close()

	out := make(map[string]*job.Job, len(jobIDs))
	for rows.Next() {
		j, err := scanJob(rows)
		if err != nil {
			return nil, err
		}
		jCopy := j
		out[j.ID] = &jCopy
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("get jobs by ids: %w", err)
	}
	return out, nil
}
