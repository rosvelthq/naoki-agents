package checkout_test

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/billing/capabilities/webhooks/checkout"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/billing"
)

func TestExecute_ClaimsAndApplies(t *testing.T) {
	events := &fakeEvents{claimed: true}
	subs := &fakeSubs{}
	tx := &testutil.MockTx{CommitFn: func() error { return nil }, RollbackFn: func() error { return nil }}
	txMgr := &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) { return ctx, tx, nil },
	}
	uc := checkout.NewUseCase(txMgr, events, subs)
	resp, err := uc.Execute(context.Background(), checkout.Command{CheckoutState: billing.CheckoutState{
		EventRID: "evt_1", OccurredAt: time.Now().UTC(), OrganizationID: "org-1",
		CustomerRID: "cus_1", SubscriptionRID: "sub_1",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Processed || !subs.applied {
		t.Fatalf("processed=%v applied=%v", resp.Processed, subs.applied)
	}
}

func TestExecute_Duplicate(t *testing.T) {
	events := &fakeEvents{claimed: false}
	subs := &fakeSubs{}
	tx := &testutil.MockTx{CommitFn: func() error { return nil }, RollbackFn: func() error { return nil }}
	txMgr := &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) { return ctx, tx, nil },
	}
	uc := checkout.NewUseCase(txMgr, events, subs)
	resp, err := uc.Execute(context.Background(), checkout.Command{CheckoutState: billing.CheckoutState{
		EventRID: "evt_1", OccurredAt: time.Now().UTC(), OrganizationID: "org-1",
		CustomerRID: "cus_1", SubscriptionRID: "sub_1",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Processed || subs.applied {
		t.Fatal("duplicate must not apply")
	}
}

type fakeEvents struct{ claimed bool }

func (f *fakeEvents) Claim(context.Context, string, string, time.Time) (bool, error) {
	return f.claimed, nil
}

type fakeSubs struct{ applied bool }

func (f *fakeSubs) EnsureForOrganization(context.Context, string) (billing.Subscription, error) {
	return billing.Subscription{}, nil
}
func (f *fakeSubs) ApplyCheckoutState(context.Context, billing.CheckoutState) error {
	f.applied = true
	return nil
}
func (f *fakeSubs) ApplyProviderState(context.Context, billing.ProviderSubscriptionState) error {
	return nil
}
func (f *fakeSubs) QueueSeatSync(context.Context, string) error { return nil }
func (f *fakeSubs) SyncSeats(context.Context, string) error     { return nil }
