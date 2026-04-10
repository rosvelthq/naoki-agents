package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) AddRepositories(ctx context.Context, repos []project.Repository) error {
	for _, repo := range repos {
		_, err := r.pg.Conn(ctx).ExecContext(ctx,
			`INSERT INTO repositories (project_id, local_path, remote, created_at, updated_at)
			 VALUES ($1, $2, $3, now(), now())`,
			repo.ProjectID, repo.LocalPath, repo.Remote,
		)
		if err != nil {
			return fmt.Errorf("insert repository: %w", err)
		}
	}
	return nil
}
