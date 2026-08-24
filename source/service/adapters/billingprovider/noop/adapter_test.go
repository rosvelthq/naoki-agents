package noop_test

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/adapters/billingprovider/noop"
	"naokiagents/service/core/ports/output"
)

func TestAdapter_Disabled(t *testing.T) {
	a := noop.New()
	if _, err := a.EnsureCustomer(context.Background(), output.BillingCustomerRequest{OrganizationID: "org-1"}); !errors.Is(err, noop.ErrDisabled) {
		t.Fatalf("err = %v", err)
	}
	if _, err := a.CreateCheckoutSession(context.Background(), output.BillingCheckoutRequest{}); !errors.Is(err, noop.ErrDisabled) {
		t.Fatalf("err = %v", err)
	}
	if _, err := a.CreatePortalSession(context.Background(), output.BillingPortalRequest{}); !errors.Is(err, noop.ErrDisabled) {
		t.Fatalf("err = %v", err)
	}
	if err := a.UpdateSubscriptionQuantity(context.Background(), "sub_1", 2); !errors.Is(err, noop.ErrDisabled) {
		t.Fatalf("err = %v", err)
	}
	if _, err := a.GetSubscription(context.Background(), "sub_1"); !errors.Is(err, noop.ErrDisabled) {
		t.Fatalf("err = %v", err)
	}
}
