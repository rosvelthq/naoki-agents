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
		`SELECT id, project_id, account_id, role_id
		 FROM prj_members
		 WHERE project_id = $1 AND account_id = $2`,
		projectID, accountID,
	).Scan(&m.ID, &m.ProjectID, &m.AccountID, &m.RoleID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query project member: %w", err)
	}
	return &m, nil
}
