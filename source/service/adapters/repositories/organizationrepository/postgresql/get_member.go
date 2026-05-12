package postgresql

import (
	"context"
	"database/sql"
	"fmt"

	"naokiagents/service/core/domain/organization"
)

func (r *Repository) GetMember(ctx context.Context, organizationID, accountID string) (*organization.Member, error) {
	var m organization.Member
	err := r.pg.Conn(ctx).QueryRowContext(ctx,
		`SELECT id, account_id, organization_id, is_organization_owner, role_id, status
		 FROM org_members
		 WHERE organization_id = $1 AND account_id = $2`,
		organizationID, accountID,
	).Scan(&m.ID, &m.AccountID, &m.OrganizationID,
		&m.IsOrganizationOwner, &m.RoleID, &m.Status)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("query member: %w", err)
	}
	return &m, nil
}
