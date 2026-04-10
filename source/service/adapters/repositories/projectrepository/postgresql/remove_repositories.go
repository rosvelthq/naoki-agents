package postgresql

import (
	"context"
	"fmt"
)

func (r *Repository) RemoveRepositories(ctx context.Context, projectID string, refs []string) error {
	for _, ref := range refs {
		_, err := r.pg.Conn(ctx).ExecContext(ctx,
			`DELETE FROM repositories
			 WHERE project_id = $1 AND (local_path = $2 OR remote = $2)`,
			projectID, ref,
		)
		if err != nil {
			return fmt.Errorf("delete repository %s: %w", ref, err)
		}
	}
	return nil
}
