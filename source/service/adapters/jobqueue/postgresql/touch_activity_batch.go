package postgresql

import (
	"context"
	"fmt"
)

// TouchActivityBatch sets last_activity_at for RUNNING jobs in ids.
func (r *Repository) TouchActivityBatch(ctx context.Context, jobIDs []string) error {
	if len(jobIDs) == 0 {
		return nil
	}
	inClause, args := uuidINPlaceholders(jobIDs)
	query := fmt.Sprintf(`
		UPDATE orc_jobs
		SET last_activity_at = now(), updated_at = now()
		WHERE status = 'RUNNING'
		  AND id IN (%s)`, inClause)
	_, err := r.pg.Conn(ctx).ExecContext(ctx, query, args...)
	return err
}
