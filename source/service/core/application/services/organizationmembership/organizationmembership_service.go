package organizationmembership

import (
	"context"

	"naokiagents/service/core/ports/output"
)

// Service adds organization members with owner privileges.
type Service interface {
	// AddOwnerMember inserts the account as a member and marks them organization owner.
	// ctx must carry an active repository transaction (see output.TxManager.Begin);
	// both repository calls run on that transaction and roll back with the caller on failure.
	AddOwnerMember(ctx context.Context, orgID, accountID string) error
}

type service struct {
	orgs output.OrganizationRepository
}

func NewService(orgs output.OrganizationRepository) Service {
	return &service{orgs: orgs}
}
