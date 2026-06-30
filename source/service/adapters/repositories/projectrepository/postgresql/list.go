package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) List(ctx context.Context, offset, limit int) ([]project.Summary, int, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT p.id,
		        p.name,
		        (SELECT count(*) FROM vcs_links WHERE organization_id = p.organization_id AND project_id = p.id),
		        count(*) OVER() AS total
		 FROM prj_projects p
		 WHERE p.organization_id = $1
		 ORDER BY p.name
		 OFFSET $2 LIMIT NULLIF($3, 0)`,
		r.org.ID(), offset, limit,
	)
	if err != nil {
		return nil, 0, fmt.Errorf("query projects: %w", err)
	}
	defer rows.Close()

	var items []project.Summary
	var total int
	for rows.Next() {
		var s project.Summary
		if err := rows.Scan(&s.ID, &s.Name, &s.Repositories, &total); err != nil {
			return nil, 0, fmt.Errorf("scan project: %w", err)
		}
		items = append(items, s)
	}
	return items, total, rows.Err()
}
