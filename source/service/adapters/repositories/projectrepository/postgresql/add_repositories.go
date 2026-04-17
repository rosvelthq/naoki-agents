package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) AddRepositories(ctx context.Context, repos []project.Repository) error {
	for i := range repos {
		err := r.pg.Conn(ctx).QueryRowContext(ctx,
			`INSERT INTO repositories (project_id, local_path, remote, base_branch, created_at, updated_at)
			 VALUES ($1, $2, $3, $4, now(), now())
			 RETURNING id`,
			repos[i].ProjectID, repos[i].LocalPath, repos[i].Remote, repos[i].BaseBranch,
		).Scan(&repos[i].ID)
		if err != nil {
			return fmt.Errorf("insert repository: %w", err)
		}
	}
	return nil
}
