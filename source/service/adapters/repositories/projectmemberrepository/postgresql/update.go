package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) Update(ctx context.Context, member project.Member) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE prj_members SET role_id = $1, updated_at = now()
		 WHERE organization_id = $2 AND project_id = $3 AND account_id = $4`,
		member.RoleID, r.org.ID(), member.ProjectID, member.AccountID,
	)
	if err != nil {
		return fmt.Errorf("update project member: %w", err)
	}
	return nil
}
