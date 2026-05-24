package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/organization"
)

func (r *Repository) ListMembers(ctx context.Context, organizationID string) ([]organization.Member, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT om.id, om.account_id, om.organization_id, om.is_organization_owner, om.role_id, om.status
		 FROM org_members om
		 WHERE om.organization_id = $1
		 ORDER BY om.is_organization_owner DESC, om.account_id ASC`,
		organizationID,
	)
	if err != nil {
		return nil, fmt.Errorf("query members: %w", err)
	}
	defer rows.Close()

	var out []organization.Member
	for rows.Next() {
		var m organization.Member
		if err := rows.Scan(&m.ID, &m.AccountID, &m.OrganizationID,
			&m.IsOrganizationOwner, &m.RoleID, &m.Status); err != nil {
			return nil, fmt.Errorf("scan member: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate members: %w", err)
	}
	return out, nil
}
