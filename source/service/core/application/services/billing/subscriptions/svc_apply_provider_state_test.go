package subscriptions

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/billing"
)

func TestApplyProviderState_ResolvesPrice(t *testing.T) {
	pro := proPerSeat()
	free := freePkg()
	subs := &fakeSubs{ensured: billing.Subscription{OrganizationID: "org-1", CustomerRID: "cus_1"}}
	svc := newTestService(true, fakePlans{pkg: &free, byPrice: map[string]*billing.Package{"price_pro": &pro}}, subs, nil, nil, nil)
	now := time.Now().UTC()
	err := svc.ApplyProviderState(context.Background(), billing.ProviderSubscriptionState{
		EventRID: "evt_1", OccurredAt: now, OrganizationID: "org-1",
		CustomerRID: "cus_1", SubscriptionRID: "sub_1", PriceRID: "price_pro",
		Status: billing.SubscriptionActive, Seats: 2,
		CurrentPeriodStart: now, CurrentPeriodEnd: now.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if subs.appliedPkg == nil || subs.appliedPkg.Code != "pro" {
		t.Fatalf("%+v", subs.appliedPkg)
	}
}

func TestApplyProviderState_UnknownPrice(t *testing.T) {
	free := freePkg()
	svc := newTestService(true, fakePlans{pkg: &free}, &fakeSubs{ensured: billing.Subscription{OrganizationID: "org-1"}}, nil, nil, nil)
	now := time.Now().UTC()
	err := svc.ApplyProviderState(context.Background(), billing.ProviderSubscriptionState{
		EventRID: "evt_1", OccurredAt: now, OrganizationID: "org-1",
		CustomerRID: "cus_1", SubscriptionRID: "sub_1", PriceRID: "price_unknown",
		Status: billing.SubscriptionActive, Seats: 1,
		CurrentPeriodStart: now, CurrentPeriodEnd: now.Add(time.Hour),
	})
	if !errors.Is(err, billing.ErrPlanNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestApplyProviderState_SubscriptionConflict(t *testing.T) {
	free := freePkg()
	svc := newTestService(true, fakePlans{pkg: &free}, &fakeSubs{ensured: billing.Subscription{
		OrganizationID: "org-1", SubscriptionRID: "sub_other",
	}}, nil, nil, nil)
	now := time.Now().UTC()
	err := svc.ApplyProviderState(context.Background(), billing.ProviderSubscriptionState{
		EventRID: "evt_1", OccurredAt: now, OrganizationID: "org-1",
		CustomerRID: "cus_1", SubscriptionRID: "sub_1", PriceRID: "price_pro",
		Status: billing.SubscriptionActive, Seats: 1,
		CurrentPeriodStart: now, CurrentPeriodEnd: now.Add(time.Hour),
	})
	if !errors.Is(err, billing.ErrSubscriptionConflict) {
		t.Fatalf("err = %v", err)
	}
}

func TestApplyProviderState_DeletedUsesFree(t *testing.T) {
	free := freePkg()
	subs := &fakeSubs{ensured: billing.Subscription{OrganizationID: "org-1", CustomerRID: "cus_1", SubscriptionRID: "sub_1"}}
	orgs := &testutil.MockOrganizationRepository{
		CountActiveMembersFn: func(context.Context, string) (int64, error) { return 0, nil },
	}
	svc := newTestService(true, fakePlans{pkg: &free}, subs, orgs, nil, nil)
	now := time.Now().UTC()
	err := svc.ApplyProviderState(context.Background(), billing.ProviderSubscriptionState{
		EventRID: "evt_del", OccurredAt: now, OrganizationID: "org-1",
		CustomerRID: "cus_1", SubscriptionRID: "sub_1", Deleted: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if subs.applied == nil || subs.applied.Status != billing.SubscriptionCanceled || subs.applied.Seats != 1 {
		t.Fatalf("%+v", subs.applied)
	}
	if subs.appliedPkg == nil || subs.appliedPkg.Code != "free" {
		t.Fatalf("%+v", subs.appliedPkg)
	}
}

func TestApplyProviderState_OutOfOrderPeriod(t *testing.T) {
	free := freePkg()
	svc := newTestService(true, fakePlans{pkg: &free}, &fakeSubs{ensured: billing.Subscription{OrganizationID: "org-1"}}, nil, nil, nil)
	now := time.Now().UTC()
	err := svc.ApplyProviderState(context.Background(), billing.ProviderSubscriptionState{
		EventRID: "evt_1", OccurredAt: now, OrganizationID: "org-1",
		CustomerRID: "cus_1", SubscriptionRID: "sub_1", PriceRID: "price_pro",
		Status: billing.SubscriptionActive, Seats: 1,
		CurrentPeriodStart: now, CurrentPeriodEnd: now.Add(-time.Hour),
	})
	if !errors.Is(err, billing.ErrInvalidSyncState) {
		t.Fatalf("err = %v", err)
	}
}
