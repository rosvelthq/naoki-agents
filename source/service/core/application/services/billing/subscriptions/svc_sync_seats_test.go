package subscriptions

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/ports/output"
)

func TestSyncSeats_Unchanged(t *testing.T) {
	pro := proPerSeat()
	provider := &fakeProvider{}
	subs := &fakeSubs{ensured: billing.Subscription{
		OrganizationID: "org-1", Package: pro, Status: billing.SubscriptionActive,
		SubscriptionRID: "sub_1", Seats: 2,
	}}
	orgs := &testutil.MockOrganizationRepository{
		CountActiveMembersFn: func(context.Context, string) (int64, error) { return 2, nil },
	}
	svc := newTestService(true, fakePlans{pkg: ptr(freePkg())}, subs, orgs, provider, nil)
	if err := svc.SyncSeats(context.Background(), "org-1"); err != nil {
		t.Fatal(err)
	}
	if provider.quantity != 0 {
		t.Fatal("should not call provider when unchanged")
	}
}

func TestSyncSeats_Increase(t *testing.T) {
	pro := proPerSeat()
	provider := &fakeProvider{}
	subs := &fakeSubs{ensured: billing.Subscription{
		OrganizationID: "org-1", Package: pro, Status: billing.SubscriptionActive,
		SubscriptionRID: "sub_1", Seats: 1,
	}}
	orgs := &testutil.MockOrganizationRepository{
		CountActiveMembersFn: func(context.Context, string) (int64, error) { return 4, nil },
	}
	svc := newTestService(true, fakePlans{pkg: ptr(freePkg())}, subs, orgs, provider, nil)
	if err := svc.SyncSeats(context.Background(), "org-1"); err != nil {
		t.Fatal(err)
	}
	if provider.quantity != 4 || provider.quantityRID != "sub_1" {
		t.Fatalf("qty=%d rid=%s", provider.quantity, provider.quantityRID)
	}
	if subs.updatedSeats != 4 {
		t.Fatalf("db seats = %d", subs.updatedSeats)
	}
}

func TestSyncSeats_DecreaseNormalizesZero(t *testing.T) {
	pro := proPerSeat()
	provider := &fakeProvider{}
	subs := &fakeSubs{ensured: billing.Subscription{
		OrganizationID: "org-1", Package: pro, Status: billing.SubscriptionActive,
		SubscriptionRID: "sub_1", Seats: 3,
	}}
	orgs := &testutil.MockOrganizationRepository{
		CountActiveMembersFn: func(context.Context, string) (int64, error) { return 0, nil },
	}
	svc := newTestService(true, fakePlans{pkg: ptr(freePkg())}, subs, orgs, provider, nil)
	if err := svc.SyncSeats(context.Background(), "org-1"); err != nil {
		t.Fatal(err)
	}
	if provider.quantity != 1 {
		t.Fatalf("qty=%d", provider.quantity)
	}
}

func TestSyncSeats_ProviderFailureDoesNotUpdateDB(t *testing.T) {
	pro := proPerSeat()
	provider := &fakeProvider{err: errors.New("stripe 500")}
	subs := &fakeSubs{ensured: billing.Subscription{
		OrganizationID: "org-1", Package: pro, Status: billing.SubscriptionActive,
		SubscriptionRID: "sub_1", Seats: 1,
	}}
	orgs := &testutil.MockOrganizationRepository{
		CountActiveMembersFn: func(context.Context, string) (int64, error) { return 5, nil },
	}
	svc := newTestService(true, fakePlans{pkg: ptr(freePkg())}, subs, orgs, provider, nil)
	err := svc.SyncSeats(context.Background(), "org-1")
	if !errors.Is(err, output.ErrInfrastructure) {
		t.Fatalf("err = %v", err)
	}
	if subs.updatedSeats != 0 {
		t.Fatalf("db updated seats = %d", subs.updatedSeats)
	}
}

func TestSyncSeats_FlatNoop(t *testing.T) {
	free := freePkg()
	provider := &fakeProvider{}
	subs := &fakeSubs{ensured: billing.Subscription{
		OrganizationID: "org-1", Package: free, Status: billing.SubscriptionActive, SubscriptionRID: "sub_1", Seats: 1,
	}}
	svc := newTestService(true, fakePlans{pkg: &free}, subs, nil, provider, nil)
	if err := svc.SyncSeats(context.Background(), "org-1"); err != nil {
		t.Fatal(err)
	}
	if provider.quantity != 0 {
		t.Fatal("flat should skip provider")
	}
}
