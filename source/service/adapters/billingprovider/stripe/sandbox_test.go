//go:build sandbox

package stripe_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v82"

	stripeadapter "naokiagents/service/adapters/billingprovider/stripe"
	"naokiagents/service/core/ports/output"
)

// Run:
//
//	STRIPE_SECRET_KEY=sk_test_... go test -tags=sandbox ./source/service/adapters/billingprovider/stripe/ -count=1 -v -run Sandbox
//
// Never commit the key. Prefer rotating after pasting into chat.
func TestSandbox_GhostCustomerAndCheckout(t *testing.T) {
	key := strings.TrimSpace(os.Getenv("STRIPE_SECRET_KEY"))
	if key == "" {
		t.Skip("STRIPE_SECRET_KEY not set")
	}
	if !strings.HasPrefix(key, "sk_test_") {
		t.Fatal("sandbox test requires sk_test_ key")
	}

	ctx := context.Background()
	a := stripeadapter.New(key)
	orgID := "sandbox-org-" + time.Now().UTC().Format("20060102150405")

	cus, err := a.EnsureCustomer(ctx, output.BillingCustomerRequest{
		OrganizationID:   orgID,
		OrganizationName: "Sandbox Org",
	})
	if err != nil {
		t.Fatalf("ensure customer: %v", err)
	}
	t.Logf("created customer %s", cus)

	client := stripe.NewClient(key)
	if _, err := client.V1Customers.Delete(ctx, cus, nil); err != nil {
		t.Fatalf("delete customer: %v", err)
	}

	priceID := strings.TrimSpace(os.Getenv("STRIPE_TEST_PRICE_ID"))
	if priceID == "" {
		product, err := client.V1Products.Create(ctx, &stripe.ProductCreateParams{
			Name: stripe.String("Naoki sandbox " + orgID),
		})
		if err != nil {
			t.Fatalf("create product: %v", err)
		}
		price, err := client.V1Prices.Create(ctx, &stripe.PriceCreateParams{
			Product:    stripe.String(product.ID),
			Currency:   stripe.String("usd"),
			UnitAmount: stripe.Int64(1000),
			Recurring:  &stripe.PriceCreateRecurringParams{Interval: stripe.String("month")},
		})
		if err != nil {
			t.Fatalf("create price: %v", err)
		}
		priceID = price.ID
		t.Logf("created price %s", priceID)
	}

	_, err = a.CreateCheckoutSession(ctx, output.BillingCheckoutRequest{
		OrganizationID: orgID,
		CustomerRID:    cus,
		PriceRID:       priceID,
		Quantity:       1,
		SuccessURL:     "http://localhost/billing?checkout=success",
		CancelURL:      "http://localhost/billing?checkout=cancel",
	})
	if !errors.Is(err, output.ErrBillingCustomerMissing) {
		t.Fatalf("expected ErrBillingCustomerMissing, got %v", err)
	}

	replacement, err := a.EnsureCustomer(ctx, output.BillingCustomerRequest{
		OrganizationID:   orgID,
		OrganizationName: "Sandbox Org",
		ForceNew:         true,
	})
	if err != nil {
		t.Fatalf("recreate customer: %v", err)
	}
	if replacement == "" || replacement == cus {
		t.Fatalf("replacement customer = %q old = %q", replacement, cus)
	}

	sess, err := a.CreateCheckoutSession(ctx, output.BillingCheckoutRequest{
		OrganizationID: orgID,
		CustomerRID:    replacement,
		PriceRID:       priceID,
		Quantity:       1,
		SuccessURL:     "http://localhost/billing?checkout=success",
		CancelURL:      "http://localhost/billing?checkout=cancel",
	})
	if err != nil {
		t.Fatalf("checkout after recreate: %v", err)
	}
	if sess.URL == "" {
		t.Fatal("empty checkout url")
	}
	t.Logf("checkout url ok (len=%d)", len(sess.URL))
}
