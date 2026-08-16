package subscriptions

import (
	"context"
	"errors"
	"testing"
	"time"

	"naokiagents/service/core/domain/billing"
)

func TestApplyCheckoutState_Binds(t *testing.T) {
	subs := &fakeSubs{ensured: billing.Subscription{OrganizationID: "org-1", Status: billing.SubscriptionActive}}
	svc := newTestService(true, fakePlans{pkg: ptr(freePkg())}, subs, nil, nil, nil)
	state := billing.CheckoutState{
		EventRID: "evt_1", OccurredAt: time.Now().UTC(), OrganizationID: "org-1",
		CustomerRID: "cus_1", SubscriptionRID: "sub_1",
	}
	if err := svc.ApplyCheckoutState(context.Background(), state); err != nil {
		t.Fatal(err)
	}
	if subs.bound == nil || subs.bound.SubscriptionRID != "sub_1" {
		t.Fatalf("%+v", subs.bound)
	}
}

func TestApplyCheckoutState_CustomerConflict(t *testing.T) {
	subs := &fakeSubs{ensured: billing.Subscription{OrganizationID: "org-1", CustomerRID: "cus_other"}}
	svc := newTestService(true, fakePlans{pkg: ptr(freePkg())}, subs, nil, nil, nil)
	err := svc.ApplyCheckoutState(context.Background(), billing.CheckoutState{
		EventRID: "evt_1", OccurredAt: time.Now().UTC(), OrganizationID: "org-1",
		CustomerRID: "cus_1", SubscriptionRID: "sub_1",
	})
	if !errors.Is(err, billing.ErrCustomerConflict) {
		t.Fatalf("err = %v", err)
	}
}

func TestApplyCheckoutState_SubscriptionConflict(t *testing.T) {
	subs := &fakeSubs{ensured: billing.Subscription{
		OrganizationID: "org-1", CustomerRID: "cus_1", SubscriptionRID: "sub_other",
	}}
	svc := newTestService(true, fakePlans{pkg: ptr(freePkg())}, subs, nil, nil, nil)
	err := svc.ApplyCheckoutState(context.Background(), billing.CheckoutState{
		EventRID: "evt_1", OccurredAt: time.Now().UTC(), OrganizationID: "org-1",
		CustomerRID: "cus_1", SubscriptionRID: "sub_1",
	})
	if !errors.Is(err, billing.ErrSubscriptionConflict) {
		t.Fatalf("err = %v", err)
	}
	if subs.bound != nil {
		t.Fatal("must not bind over an existing subscription_rid")
	}
}

func TestApplyCheckoutState_RejectsIncomplete(t *testing.T) {
	svc := newTestService(true, fakePlans{pkg: ptr(freePkg())}, &fakeSubs{ensured: billing.Subscription{OrganizationID: "org-1"}}, nil, nil, nil)
	if err := svc.ApplyCheckoutState(context.Background(), billing.CheckoutState{}); err == nil {
		t.Fatal("expected error")
	}
}

func ptr[T any](v T) *T { return &v }
