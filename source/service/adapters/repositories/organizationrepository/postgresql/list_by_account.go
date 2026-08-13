package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/organization"
)

func (r *Repository) ListByAccount(ctx context.Context, accountID string) ([]organization.OrganizationWithMembership, error) {
	rows, err := r.pg.Conn(ctx).QueryContext(ctx,
		`SELECT o.id, o.name, o.namespace, o.creator_account_id,
		        ao.is_organization_owner, ao.role_id
		 FROM org_organizations o
		 INNER JOIN org_members ao ON ao.organization_id = o.id
		 WHERE ao.account_id = $1
		   AND o.deleted_at IS NULL
		 ORDER BY o.name ASC`,
		accountID,
	)
	if err != nil {
		return nil, fmt.Errorf("query organizations for account: %w", err)
	}
	defer rows.Close()

	var out []organization.OrganizationWithMembership
	for rows.Next() {
		var o organization.OrganizationWithMembership
		if err := rows.Scan(&o.ID, &o.Name, &o.Namespace, &o.CreatorAccountID,
			&o.IsOrganizationOwner, &o.RoleID); err != nil {
			return nil, fmt.Errorf("scan organization: %w", err)
		}
		out = append(out, o)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate organizations: %w", err)
	}
	return out, nil
}
