package testutil

import (
	"context"

	organizationmembership "naokiagents/service/core/application/services/organizationmembership"
	organizationprovision "naokiagents/service/core/application/services/organizationprovision"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/output"
)

// NewOrganizationProvision builds the org post-create hook chain (RBAC + default catalog) for tests.
func NewOrganizationProvision(orgs output.OrganizationRepository) organizationprovision.Service {
	return organizationprovision.NewService(
		organizationmembership.NewService(orgs),
		func(_ string) output.OrgAgentRepository {
			return &MockOrgAgentRepository{
				CreateFn: func(_ context.Context, _ organization.Agent) (string, error) { return "agent-1", nil },
			}
		},
		&MockBucketRepository{},
	)
}
