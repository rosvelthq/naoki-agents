package stripe_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stripe/stripe-go/v82"

	stripeadapter "naokiagents/service/adapters/billingprovider/stripe"
	"naokiagents/service/core/ports/output"
)

func TestIdempotencyKeys(t *testing.T) {
	if got := stripeadapter.CustomerIdempotencyKey("org-1"); got != "billing:customer:org-1" {
		t.Fatalf("customer key = %q", got)
	}
	if got := stripeadapter.CheckoutIdempotencyKey("org-1", "cus_1", "price_1", 3); got != "billing:checkout:org-1:cus_1:price_1:3" {
		t.Fatalf("checkout key = %q", got)
	}
}

func TestNewPanicsWithoutKey(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	stripeadapter.New("")
}

func TestMapProviderError(t *testing.T) {
	err := stripeadapter.MapProviderError(&stripe.Error{HTTPStatusCode: http.StatusTooManyRequests})
	if !errors.Is(err, output.ErrInfrastructure) {
		t.Fatalf("429 err = %v", err)
	}
	err = stripeadapter.MapProviderError(&stripe.Error{HTTPStatusCode: http.StatusInternalServerError})
	if !errors.Is(err, output.ErrInfrastructure) {
		t.Fatalf("500 err = %v", err)
	}
	plain := errors.New("card declined")
	if got := stripeadapter.MapProviderError(plain); !errors.Is(got, plain) {
		t.Fatalf("plain = %v", got)
	}
	err = stripeadapter.MapProviderError(context.DeadlineExceeded)
	if !errors.Is(err, output.ErrInfrastructure) {
		t.Fatalf("timeout err = %v", err)
	}
	err = stripeadapter.MapProviderError(&stripe.Error{
		Code:  stripe.ErrorCodeResourceMissing,
		Param: "customer",
		Msg:   "No such customer: 'cus_x'",
	})
	if !errors.Is(err, output.ErrBillingCustomerMissing) {
		t.Fatalf("missing customer err = %v", err)
	}
}
