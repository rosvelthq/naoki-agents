package output

import (
	"context"

	"naokiagents/service/core/domain/organization"
)

type OrganizationRepository interface {
	Create(ctx context.Context, org organization.Organization) (string, error)
	AddMember(ctx context.Context, accountID, organizationID string) error
	IsMember(ctx context.Context, accountID, organizationID string) (bool, error)
}
