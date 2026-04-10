package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) List(ctx context.Context, organizationID string) ([]project.Summary, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT p.name,
		        (SELECT count(*) FROM repositories WHERE project_id = p.id),
		        (SELECT count(*) FROM isstrackers WHERE project_id = p.id)
		 FROM projects p
		 WHERE p.organization_id = $1
		 ORDER BY p.name`,
		organizationID,
	)
	if err != nil {
		return nil, fmt.Errorf("query projects: %w", err)
	}
	defer rows.Close()

	var items []project.Summary
	for rows.Next() {
		var s project.Summary
		if err := rows.Scan(&s.Name, &s.Repositories, &s.IssTrackers); err != nil {
			return nil, fmt.Errorf("scan project: %w", err)
		}
		items = append(items, s)
	}
	return items, rows.Err()
}
