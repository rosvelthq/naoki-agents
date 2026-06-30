package postgresql

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) Get(ctx context.Context, projectID, accountID string) (*project.Member, error) {
	var m project.Member
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, organization_id, project_id, account_id, role_id
		 FROM prj_members
		 WHERE organization_id = $1 AND project_id = $2 AND account_id = $3`,
		r.org.ID(), projectID, accountID,
	).Scan(&m.ID, &m.OrganizationID, &m.ProjectID, &m.AccountID, &m.RoleID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query project member: %w", err)
	}
	return &m, nil
}
