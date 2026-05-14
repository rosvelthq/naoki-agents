package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) List(ctx context.Context, projectID string) ([]project.Member, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, project_id, account_id, role_id
		 FROM prj_members
		 WHERE project_id = $1
		 ORDER BY account_id ASC`,
		projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("query project members: %w", err)
	}
	defer rows.Close()

	var out []project.Member
	for rows.Next() {
		var m project.Member
		if err := rows.Scan(&m.ID, &m.ProjectID, &m.AccountID, &m.RoleID); err != nil {
			return nil, fmt.Errorf("scan project member: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate project members: %w", err)
	}
	return out, nil
}
