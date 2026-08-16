package mock_test

import (
	"context"
	"errors"
	"testing"

	billingmock "naokiagents/service/adapters/billingprovider/mock"
	"naokiagents/service/core/ports/output"
)

func TestAdapter_RecordsCalls(t *testing.T) {
	a := billingmock.New()
	id, err := a.EnsureCustomer(context.Background(), output.BillingCustomerRequest{OrganizationID: "org-1"})
	if err != nil || id != "cus_mock_org-1" {
		t.Fatalf("customer = %q err=%v", id, err)
	}
	sess, err := a.CreateCheckoutSession(context.Background(), output.BillingCheckoutRequest{Quantity: 2})
	if err != nil || sess.URL == "" {
		t.Fatalf("checkout = %+v err=%v", sess, err)
	}
	if err := a.UpdateSubscriptionQuantity(context.Background(), "sub_1", 3); err != nil {
		t.Fatal(err)
	}
	if len(a.Calls) != 3 {
		t.Fatalf("calls = %d", len(a.Calls))
	}
}

func TestAdapter_ConfiguredError(t *testing.T) {
	a := billingmock.New()
	a.QuantityErr = errors.New("stripe down")
	if err := a.UpdateSubscriptionQuantity(context.Background(), "sub_1", 2); err == nil {
		t.Fatal("expected error")
	}
}
