package subscription_test

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/application/usecases/billing/capabilities/webhooks/subscription"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/billing"
)

func TestExecute_Created(t *testing.T) {
	events := &fakeEvents{claimed: true}
	subs := &fakeSubs{}
	tx := &testutil.MockTx{CommitFn: func() error { return nil }, RollbackFn: func() error { return nil }}
	txMgr := &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) { return ctx, tx, nil },
	}
	uc := subscription.NewUseCase(txMgr, events, subs)
	now := time.Now().UTC()
	resp, err := uc.Execute(context.Background(), subscription.Command{
		ProviderSubscriptionState: billing.ProviderSubscriptionState{
			EventRID: "evt_1", OccurredAt: now, OrganizationID: "org-1",
			CustomerRID: "cus_1", SubscriptionRID: "sub_1",
		},
		EventType: "customer.subscription.created",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !resp.Processed || events.typ != "customer.subscription.created" || !subs.applied {
		t.Fatalf("processed=%v type=%s applied=%v", resp.Processed, events.typ, subs.applied)
	}
}

func TestExecute_Duplicate(t *testing.T) {
	events := &fakeEvents{claimed: false}
	subs := &fakeSubs{}
	tx := &testutil.MockTx{CommitFn: func() error { return nil }, RollbackFn: func() error { return nil }}
	txMgr := &testutil.MockTxManager{
		BeginFn: func(ctx context.Context) (context.Context, *testutil.MockTx, error) { return ctx, tx, nil },
	}
	uc := subscription.NewUseCase(txMgr, events, subs)
	now := time.Now().UTC()
	resp, err := uc.Execute(context.Background(), subscription.Command{
		ProviderSubscriptionState: billing.ProviderSubscriptionState{
			EventRID: "evt_1", OccurredAt: now, OrganizationID: "org-1",
			CustomerRID: "cus_1", SubscriptionRID: "sub_1",
		},
		EventType: "customer.subscription.updated",
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Processed || subs.applied {
		t.Fatal("duplicate must not apply")
	}
}

type fakeEvents struct {
	claimed bool
	typ     string
}

func (f *fakeEvents) Claim(_ context.Context, _, eventType string, _ time.Time) (bool, error) {
	f.typ = eventType
	return f.claimed, nil
}

type fakeSubs struct{ applied bool }

func (f *fakeSubs) EnsureForOrganization(context.Context, string) (billing.Subscription, error) {
	return billing.Subscription{}, nil
}
func (f *fakeSubs) ApplyCheckoutState(context.Context, billing.CheckoutState) error { return nil }
func (f *fakeSubs) ApplyProviderState(context.Context, billing.ProviderSubscriptionState) error {
	f.applied = true
	return nil
}
func (f *fakeSubs) QueueSeatSync(context.Context, string) error { return nil }
func (f *fakeSubs) SyncSeats(context.Context, string) error     { return nil }
