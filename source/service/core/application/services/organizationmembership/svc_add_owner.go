package organizationmembership

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/organization"
)

func (s *service) AddOwnerMember(ctx context.Context, orgID, accountID string) error {
	if err := s.orgs.AddMember(ctx, accountID, orgID); err != nil {
		return fmt.Errorf("add member: %w", err)
	}
	if err := s.orgs.UpdateMember(ctx, organization.Member{
		OrganizationID:      orgID,
		AccountID:           accountID,
		IsOrganizationOwner: true,
		RoleID:              nil,
		Status:              "ACTIVE",
	}); err != nil {
		return fmt.Errorf("set owner: %w", err)
	}
	return nil
}
