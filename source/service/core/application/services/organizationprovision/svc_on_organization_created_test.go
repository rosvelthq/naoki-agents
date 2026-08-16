package organizationprovision_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/services/organizationmembership"
	"naokiagents/service/core/application/services/organizationprovision"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/domain/storageobject"
	"naokiagents/service/core/ports/output"
)

func TestOnOrganizationCreated_RunsRBACAndDefaultCatalog(t *testing.T) {
	var memberAdded bool
	var ownerSet bool
	var agentCreated bool

	orgs := &testutil.MockOrganizationRepository{
		AddMemberFn: func(_ context.Context, accountID, organizationID string) error {
			if accountID == "acct-1" && organizationID == "org-1" {
				memberAdded = true
			}
			return nil
		},
		UpdateMemberFn: func(_ context.Context, m organization.Member) error {
			if m.IsOrganizationOwner && m.OrganizationID == "org-1" && m.AccountID == "acct-1" {
				ownerSet = true
			}
			return nil
		},
	}

	agents := &testutil.MockOrgAgentRepository{
		CreateFn: func(_ context.Context, ag organization.Agent) (string, error) {
			if ag.OrganizationID != "org-1" {
				t.Fatalf("agent org = %q", ag.OrganizationID)
			}
			agentCreated = true
			return "agent-1", nil
		},
	}

	var bucketEnsured bool
	buckets := &testutil.MockBucketRepository{
		EnsureForOrganizationFn: func(_ context.Context, organizationID string) (storageobject.Bucket, error) {
			if organizationID == "org-1" {
				bucketEnsured = true
			}
			return storageobject.Bucket{ID: "bucket-1", StorageName: storageobject.OrganizationStorageName(organizationID)}, nil
		},
	}

	var billingEnsured bool
	subs := &testutil.MockSubscriptionsService{
		EnsureForOrganizationFn: func(_ context.Context, organizationID string) (billing.Subscription, error) {
			if organizationID == "org-1" {
				billingEnsured = true
			}
			return billing.Subscription{OrganizationID: organizationID, Status: billing.SubscriptionActive, Seats: 1}, nil
		},
	}

	svc := organizationprovision.NewService(
		organizationmembership.NewService(orgs),
		func(string) output.OrgAgentRepository { return agents },
		buckets,
		subs,
	)

	if err := svc.OnOrganizationCreated(context.Background(), "org-1", "acct-1"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !memberAdded || !ownerSet {
		t.Fatal("rbac hook did not run")
	}
	if !agentCreated {
		t.Fatal("default catalog hook did not create agent")
	}
	if !bucketEnsured {
		t.Fatal("storage_bucket hook did not ensure org bucket")
	}
	if !billingEnsured {
		t.Fatal("billing hook did not ensure free subscription")
	}
}
