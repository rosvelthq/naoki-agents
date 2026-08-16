package subscriptions

import (
	"context"
	"testing"

	"naokiagents/service/core/domain/billing"
)

func TestEnsureForOrganization_InsertsFree(t *testing.T) {
	free := freePkg()
	subs := &fakeSubs{ensured: billing.Subscription{OrganizationID: "org-1", Package: free, Status: billing.SubscriptionActive, Seats: 1}}
	svc := newTestService(false, fakePlans{pkg: &free}, subs, nil, nil, nil)
	got, err := svc.EnsureForOrganization(context.Background(), "org-1")
	if err != nil {
		t.Fatal(err)
	}
	if got.OrganizationID != "org-1" || got.Package.Code != "free" {
		t.Fatalf("%+v", got)
	}
	if subs.planID != "plan-free" {
		t.Fatalf("plan id = %q", subs.planID)
	}
}

func TestEnsureForOrganization_RequiresOrg(t *testing.T) {
	svc := newTestService(false, fakePlans{pkg: &billing.Package{ID: "p"}}, &fakeSubs{}, nil, nil, nil)
	if _, err := svc.EnsureForOrganization(context.Background(), ""); err == nil {
		t.Fatal("expected error")
	}
}
