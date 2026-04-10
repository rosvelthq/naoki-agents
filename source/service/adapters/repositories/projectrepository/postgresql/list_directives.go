package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) ListDirectives(ctx context.Context, projectID string, kind *project.DirectiveKind) ([]project.Directive, error) {
	var query string
	var args []any

	if kind != nil {
		query = `SELECT id, project_id, kind, name, content
		         FROM directives
		         WHERE project_id = $1 AND kind = $2
		         ORDER BY kind, name`
		args = []any{projectID, string(*kind)}
	} else {
		query = `SELECT id, project_id, kind, name, content
		         FROM directives
		         WHERE project_id = $1
		         ORDER BY kind, name`
		args = []any{projectID}
	}

	rows, err := r.pg.Conn(ctx).QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query directives: %w", err)
	}
	defer rows.Close()

	var items []project.Directive
	for rows.Next() {
		var d project.Directive
		if err := rows.Scan(&d.ID, &d.ProjectID, &d.Kind, &d.Name, &d.Content); err != nil {
			return nil, fmt.Errorf("scan directive: %w", err)
		}
		items = append(items, d)
	}
	return items, rows.Err()
}
