package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/project"
)

func (r *Repository) List(ctx context.Context, projectID string) ([]project.Member, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT id, organization_id, project_id, account_id, role_id
		 FROM prj_members
		 WHERE organization_id = $1 AND project_id = $2
		 ORDER BY account_id ASC`,
		r.org.ID(), projectID,
	)
	if err != nil {
		return nil, fmt.Errorf("query project members: %w", err)
	}
	defer rows.Close()

	var out []project.Member
	for rows.Next() {
		var m project.Member
		if err := rows.Scan(&m.ID, &m.OrganizationID, &m.ProjectID, &m.AccountID, &m.RoleID); err != nil {
			return nil, fmt.Errorf("scan project member: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate project members: %w", err)
	}
	return out, nil
}
