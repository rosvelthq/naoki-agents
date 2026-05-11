package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) UpsertDirectives(ctx context.Context, directives []project.Directive) error {
	for i := range directives {
		d := &directives[i]
		err := r.pg.Conn(ctx).QueryRowContext(ctx,
			`INSERT INTO wsp_directives (project_id, kind, name, description, apply_rules, content, created_at, updated_at)
			 VALUES ($1, $2, $3, '', '{}', $4, now(), now())
			 ON CONFLICT (project_id, kind, name)
			 DO UPDATE SET content = EXCLUDED.content, updated_at = now()
			 RETURNING id`,
			d.ProjectID, string(d.Kind), d.Name, d.Content,
		).Scan(&d.ID)
		if err != nil {
			return fmt.Errorf("upsert directive %s:%s: %w", d.Kind, d.Name, err)
		}
	}
	return nil
}
