package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/services/jobmachine"
)

// GetByID returns the job row with the given ID, or (nil, nil) when no
// row matches.
func (r *Queue) GetByID(ctx context.Context, jobID string) (*jobmachine.Job, error) {
	const query = `SELECT ` + jobColumns + ` FROM orc_jobs WHERE id = $1`
	row := r.conn(ctx).QueryRowContext(ctx, query, jobID)
	j, err := scanJob(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get job by id: %w", err)
	}
	return &j, nil
}
