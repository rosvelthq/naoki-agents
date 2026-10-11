package entitlements_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/services/billing/entitlements"
	"naokiagents/service/core/domain/billing"
)

func TestSnapshot_OmitsThreadCurrent(t *testing.T) {
	svc := newEnabledService(t, 2)
	snap, err := svc.Snapshot(context.Background(), "org-1")
	if err != nil {
		t.Fatal(err)
	}
	if snap.Package.Code != "free" {
		t.Fatalf("package = %q", snap.Package.Code)
	}
	if snap.Values[billing.FeatureThreadsPerTicket].Current != nil {
		t.Fatal("threads_per_ticket current must be omitted")
	}
	if snap.Values[billing.FeatureProjects].Current == nil || *snap.Values[billing.FeatureProjects].Current != 2 {
		t.Fatalf("projects current = %+v", snap.Values[billing.FeatureProjects].Current)
	}
}

func TestSnapshot_AppliesOverride(t *testing.T) {
	f := newFixture(t)
	raised, err := billing.Limited(9)
	if err != nil {
		t.Fatal(err)
	}
	f.overrides[billing.FeatureProjects] = raised
	snap, err := f.service().Snapshot(context.Background(), "org-1")
	if err != nil {
		t.Fatal(err)
	}
	if snap.Values[billing.FeatureProjects].Limit.Value != 9 {
		t.Fatalf("override not applied: %+v", snap.Values[billing.FeatureProjects].Limit)
	}
}

func TestNewService_EnabledRequiresRepos(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	entitlements.NewService(true, "free", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
}
