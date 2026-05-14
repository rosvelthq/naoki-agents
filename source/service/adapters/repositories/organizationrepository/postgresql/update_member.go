package postgresql

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/organization"
)

func (r *Repository) UpdateMember(ctx context.Context, member organization.Member) error {
	_, err := r.pg.Conn(ctx).ExecContext(ctx,
		`UPDATE org_members
		 SET is_organization_owner = $1, role_id = $2, status = $3
		 WHERE organization_id = $4 AND account_id = $5`,
		member.IsOrganizationOwner, member.RoleID, member.Status,
		member.OrganizationID, member.AccountID,
	)
	if err != nil {
		return fmt.Errorf("update member: %w", err)
	}
	return nil
}
