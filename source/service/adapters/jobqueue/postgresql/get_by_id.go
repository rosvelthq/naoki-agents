package postgresql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"naokiagents/service/core/domain/job"
)

// GetByID returns the job row with the given ID, or (nil, nil) when no
// row matches. Callers that need to distinguish "not found" from "wrong
// state" should check for a nil return before acting.
func (r *Repository) GetByID(ctx context.Context, jobID string) (*job.Job, error) {
	const query = `SELECT ` + jobColumns + ` FROM jobs WHERE id = $1`
	row := r.pg.Conn(ctx).QueryRowContext(ctx, query, jobID)
	j, err := scanJob(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get job by id: %w", err)
	}
	return &j, nil
}
