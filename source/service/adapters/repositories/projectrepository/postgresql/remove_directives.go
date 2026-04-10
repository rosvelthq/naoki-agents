package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) RemoveDirectives(ctx context.Context, projectID string, kind project.DirectiveKind, name string) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`DELETE FROM directives
		 WHERE project_id = $1 AND kind = $2 AND name = $3`,
		projectID, string(kind), name,
	)
	if err != nil {
		return fmt.Errorf("delete directive %s:%s: %w", kind, name, err)
	}
	return nil
}
