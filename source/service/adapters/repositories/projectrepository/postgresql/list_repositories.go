package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) ListRepositories(ctx context.Context, projectID string, offset, limit int) ([]project.Repository, int, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, project_id, local_path, remote, base_branch,
		        count(*) OVER() AS total
		 FROM repositories
		 WHERE project_id = $1
		 ORDER BY created_at
		 OFFSET $2 LIMIT NULLIF($3, 0)`,
		projectID, offset, limit,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query repositories: %w", err)
	}
	defer rows.Close()

	var items []project.Repository
	var total int
	for rows.Next() {
		var repo project.Repository
		if err := rows.Scan(&repo.ID, &repo.ProjectID, &repo.LocalPath, &repo.Remote, &repo.BaseBranch, &total); err != nil {
			return nil, 0, fmt.Errorf("scan repository: %w", err)
		}
		items = append(items, repo)
	}
	return items, total, rows.Err()
}
