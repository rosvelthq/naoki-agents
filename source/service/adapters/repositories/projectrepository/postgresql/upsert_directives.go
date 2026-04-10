package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) UpsertDirectives(ctx context.Context, directives []project.Directive) error {
	for _, d := range directives {
		_, err := r.pg.Conn(ctx).ExecContext(ctx,
			`INSERT INTO directives (project_id, kind, name, description, apply_rules, content, created_at, updated_at)
			 VALUES ($1, $2, $3, '', '{}', $4, now(), now())
			 ON CONFLICT (project_id, kind, name)
			 DO UPDATE SET content = EXCLUDED.content, updated_at = now()`,
			d.ProjectID, string(d.Kind), d.Name, d.Content,
		)
		if err != nil {
			return fmt.Errorf("upsert directive %s:%s: %w", d.Kind, d.Name, err)
		}
	}
	return nil
}
