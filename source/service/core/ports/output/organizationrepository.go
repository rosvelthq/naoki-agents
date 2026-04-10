package output

import (
	"context"

	"naokiagents/service/core/domain/organization"
)

type OrganizationRepository interface {
	Create(ctx context.Context, org organization.Organization) (string, error)
	AddMember(ctx context.Context, accountID, organizationID string) error
	GetByAccountID(ctx context.Context, accountID string) (*organization.Organization, error)
}
