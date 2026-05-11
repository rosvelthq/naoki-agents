package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) ListDirectives(ctx context.Context, projectID string, kind *project.DirectiveKind, offset, limit int) ([]project.Directive, int, error) {
	var query string
	var args []any

	if kind != nil {
		query = `SELECT id, project_id, kind, name, content,
		                count(*) OVER() AS total
		         FROM wsp_directives
		         WHERE project_id = $1 AND kind = $2
		         ORDER BY kind, name
		         OFFSET $3 LIMIT NULLIF($4, 0)`
		args = []any{projectID, string(*kind), offset, limit}
	} else {
		query = `SELECT id, project_id, kind, name, content,
		                count(*) OVER() AS total
		         FROM wsp_directives
		         WHERE project_id = $1
		         ORDER BY kind, name
		         OFFSET $2 LIMIT NULLIF($3, 0)`
		args = []any{projectID, offset, limit}
	}

	rows, err := r.pg.Conn(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("query directives: %w", err)
	}
	defer rows.Close()

	var items []project.Directive
	var total int
	for rows.Next() {
		var d project.Directive
		if err := rows.Scan(&d.ID, &d.ProjectID, &d.Kind, &d.Name, &d.Content, &total); err != nil {
			return nil, 0, fmt.Errorf("scan directive: %w", err)
		}
		items = append(items, d)
	}
	return items, total, rows.Err()
}
