package entitlements_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/billing"
)

func TestCheck_AllowsUnderCap(t *testing.T) {
	svc := newEnabledService(t, 0)
	err := svc.Check(context.Background(), interfaces.EntitlementCheck{
		OrganizationID: "org-1", Feature: billing.FeatureProjects, Requested: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestCheck_RejectsAtCap(t *testing.T) {
	svc := newEnabledService(t, 1)
	err := svc.Check(context.Background(), interfaces.EntitlementCheck{
		OrganizationID: "org-1", Feature: billing.FeatureProjects, Requested: 1,
	})
	var reached *billing.ErrLimitReached
	if !errors.As(err, &reached) {
		t.Fatalf("got %v", err)
	}
	if reached.Feature != billing.FeatureProjects || reached.Limit != 1 || reached.Current != 1 {
		t.Fatalf("%+v", reached)
	}
}

func TestCheck_UnlimitedSkipsCount(t *testing.T) {
	f := newFixture(t)
	f.free.Limits.Projects = billing.Unlimited()
	f.sub.Package.Limits.Projects = billing.Unlimited()
	svc := f.service()
	f.projects.CountByOrganizationFn = func(context.Context, string) (int64, error) {
		t.Fatal("count should not run for unlimited")
		return 0, nil
	}
	if err := svc.Check(context.Background(), interfaces.EntitlementCheck{
		OrganizationID: "org-1", Feature: billing.FeatureProjects, Requested: 99,
	}); err != nil {
		t.Fatal(err)
	}
}

func TestCheck_ThreadsRequireSubject(t *testing.T) {
	svc := newEnabledService(t, 0)
	err := svc.Check(context.Background(), interfaces.EntitlementCheck{
		OrganizationID: "org-1", Feature: billing.FeatureThreadsPerTicket, Requested: 1,
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestCheck_PastDueFallsBackToFree(t *testing.T) {
	f := newFixture(t)
	f.sub.Status = billing.SubscriptionPastDue
	f.sub.Package.Limits.Projects = billing.Unlimited()
	f.projects.CountByOrganizationFn = func(context.Context, string) (int64, error) { return 1, nil }
	err := f.service().Check(context.Background(), interfaces.EntitlementCheck{
		OrganizationID: "org-1", Feature: billing.FeatureProjects, Requested: 1,
	})
	var reached *billing.ErrLimitReached
	if !errors.As(err, &reached) {
		t.Fatalf("paid limits must not apply when past_due, got %v", err)
	}
}
