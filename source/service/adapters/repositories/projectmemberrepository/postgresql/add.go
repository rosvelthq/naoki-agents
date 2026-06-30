package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) Add(ctx context.Context, member project.Member) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`INSERT INTO prj_members (organization_id, project_id, account_id, role_id, created_at, updated_at)
		 VALUES ($1, $2, $3, $4, now(), now())
		 ON CONFLICT (organization_id, project_id, account_id) DO NOTHING`,
		r.org.ID(), member.ProjectID, member.AccountID, member.RoleID,
	)
	if err != nil {
		return fmt.Errorf("insert project member: %w", err)
	}
	return nil
}
