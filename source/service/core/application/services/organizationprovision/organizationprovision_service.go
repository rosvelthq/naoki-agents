package organizationprovision

import (
	"context"

	organizationmembership "naokiagents/service/core/application/services/organizationmembership"
	"naokiagents/service/core/ports/output"
)

// Service runs post-create hooks for org_organizations (same transaction as the caller).
//
// Trigger chain (Go, not DB):
//
//	auth.users → idn_accounts        (authprovision)
//	idn_accounts → org_organizations   (authprovision | create organization)
//	org_organizations → RBAC           (hook: rbac)
//	org_organizations → default catalog (hook: default_catalog)
type Service interface {
	// OnOrganizationCreated runs registered hooks in order.
	// ctx must carry an active repository transaction.
	OnOrganizationCreated(ctx context.Context, orgID, ownerAccountID string) error
}

type hook struct {
	name string
	run  func(ctx context.Context, orgID, ownerAccountID string) error
}

type service struct {
	hooks []hook
}

func NewService(
	membership organizationmembership.Service,
	agentsForOrg func(orgID string) output.OrgAgentRepository,
	buckets output.BucketRepository,
) Service {
	s := &service{}
	s.hooks = []hook{
		{name: "rbac", run: func(ctx context.Context, orgID, ownerAccountID string) error {
			return membership.AddOwnerMember(ctx, orgID, ownerAccountID)
		}},
		{name: "default_catalog", run: func(ctx context.Context, orgID, ownerAccountID string) error {
			return s.seedDefaultCatalog(agentsForOrg(orgID))(ctx, orgID, ownerAccountID)
		}},
		// storage_bucket: insert the org's stg_buckets row (source of truth) in
		// the same create-org transaction (D-28). The physical Supabase bucket is
		// materialized lazily via ObjectStore.EnsureBucket on first upload.
		{name: "storage_bucket", run: func(ctx context.Context, orgID, _ string) error {
			_, err := buckets.EnsureForOrganization(ctx, orgID)
			return err
		}},
	}
	return s
}
