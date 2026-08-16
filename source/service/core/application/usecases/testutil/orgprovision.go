package testutil

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	organizationmembership "naokiagents/service/core/application/services/organizationmembership"
	organizationprovision "naokiagents/service/core/application/services/organizationprovision"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/output"
)

// MockSubscriptionsService is a no-op billing hook for org-provision tests.
type MockSubscriptionsService struct {
	EnsureForOrganizationFn func(ctx context.Context, organizationID string) (billing.Subscription, error)
	QueueSeatSyncFn         func(ctx context.Context, organizationID string) error
}

func (m *MockSubscriptionsService) EnsureForOrganization(ctx context.Context, organizationID string) (billing.Subscription, error) {
	if m != nil && m.EnsureForOrganizationFn != nil {
		return m.EnsureForOrganizationFn(ctx, organizationID)
	}
	return billing.Subscription{OrganizationID: organizationID, Status: billing.SubscriptionActive, Seats: 1}, nil
}
func (m *MockSubscriptionsService) ApplyCheckoutState(context.Context, billing.CheckoutState) error {
	return nil
}
func (m *MockSubscriptionsService) ApplyProviderState(context.Context, billing.ProviderSubscriptionState) error {
	return nil
}
func (m *MockSubscriptionsService) QueueSeatSync(ctx context.Context, organizationID string) error {
	if m != nil && m.QueueSeatSyncFn != nil {
		return m.QueueSeatSyncFn(ctx, organizationID)
	}
	return nil
}
func (m *MockSubscriptionsService) SyncSeats(context.Context, string) error { return nil }

// MockEntitlementsService records Check calls for quota-enforcement tests.
type MockEntitlementsService struct {
	CheckFn            func(ctx context.Context, check interfaces.EntitlementCheck) error
	CheckWithinQuotaFn func(ctx context.Context, organizationID string) error
	SnapshotFn         func(ctx context.Context, organizationID string) (interfaces.EntitlementsSnapshot, error)
	LastCheck          interfaces.EntitlementCheck
	CheckCount         int
}

func (m *MockEntitlementsService) Snapshot(ctx context.Context, organizationID string) (interfaces.EntitlementsSnapshot, error) {
	if m != nil && m.SnapshotFn != nil {
		return m.SnapshotFn(ctx, organizationID)
	}
	return interfaces.EntitlementsSnapshot{}, nil
}

func (m *MockEntitlementsService) Check(ctx context.Context, check interfaces.EntitlementCheck) error {
	if m == nil {
		return nil
	}
	m.LastCheck = check
	m.CheckCount++
	if m.CheckFn != nil {
		return m.CheckFn(ctx, check)
	}
	return nil
}

func (m *MockEntitlementsService) CheckWithinQuota(ctx context.Context, organizationID string) error {
	if m != nil && m.CheckWithinQuotaFn != nil {
		return m.CheckWithinQuotaFn(ctx, organizationID)
	}
	return nil
}

// NewOrganizationProvision builds the org post-create hook chain (RBAC + billing + default catalog) for tests.
func NewOrganizationProvision(orgs output.OrganizationRepository) organizationprovision.Service {
	return organizationprovision.NewService(
		organizationmembership.NewService(orgs),
		func(_ string) output.OrgAgentRepository {
			return &MockOrgAgentRepository{
				CreateFn: func(_ context.Context, _ organization.Agent) (string, error) { return "agent-1", nil },
			}
		},
		&MockBucketRepository{},
		&MockSubscriptionsService{},
	)
}
