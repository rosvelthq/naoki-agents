package entitlements_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/billing/entitlements"
	"naokiagents/service/core/domain/billing"
)

func TestNewService_DisabledSkipsRepos(t *testing.T) {
	svc := entitlements.NewService(false, "", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	if err := svc.Check(context.Background(), interfaces.EntitlementCheck{
		OrganizationID: "org-1", Feature: billing.FeatureProjects, Requested: 1,
	}); err != nil {
		t.Fatal(err)
	}
	snap, err := svc.Snapshot(context.Background(), "org-1")
	if err != nil {
		t.Fatal(err)
	}
	if !snap.Values[billing.FeatureProjects].Limit.Unlimited {
		t.Fatalf("disabled snapshot should be unlimited: %+v", snap.Values)
	}
}

func TestNewService_PanicsWithoutPlanCodeWhenEnabled(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	entitlements.NewService(true, "", nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
}
