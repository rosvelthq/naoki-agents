package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) ListRepositories(ctx context.Context, projectID string) ([]project.Repository, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, project_id, local_path, remote
		 FROM repositories
		 WHERE project_id = $1
		 ORDER BY created_at`,
		projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("query repositories: %w", err)
	}
	defer rows.Close()

	var items []project.Repository
	for rows.Next() {
		var repo project.Repository
		if err := rows.Scan(&repo.ID, &repo.ProjectID, &repo.LocalPath, &repo.Remote); err != nil {
			return nil, fmt.Errorf("scan repository: %w", err)
		}
		items = append(items, repo)
	}
	return items, rows.Err()
}
