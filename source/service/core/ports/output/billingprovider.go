package output

import (
	"context"
	"errors"
	"time"
)

// ErrBillingCustomerMissing means the stored Stripe customer_rid no longer exists
// (deleted, wrong mode, or ghost id). Callers should clear local customer_rid and
// EnsureCustomer with ForceNew before retrying Checkout.
var ErrBillingCustomerMissing = errors.New("billing customer missing at provider")

type BillingCustomerRequest struct {
	OrganizationID   string
	OrganizationName string
	// ForceNew bypasses Stripe idempotency reuse so a replacement customer can be
	// created after a deleted/ghost customer_rid.
	ForceNew bool
}

type BillingCheckoutRequest struct {
	OrganizationID string
	CustomerRID    string
	PriceRID       string
	Quantity       int64
	SuccessURL     string
	CancelURL      string
}

type BillingPortalRequest struct {
	CustomerRID string
	ReturnURL   string
}

type BillingSession struct {
	URL string
}

// BillingProviderSubscription is a live Stripe subscription snapshot used to
// apply plan state after checkout without waiting for a separate webhook.
type BillingProviderSubscription struct {
	OrganizationID     string
	CustomerRID        string
	SubscriptionRID    string
	PriceRID           string
	Status             string
	Seats              int64
	CurrentPeriodStart time.Time
	CurrentPeriodEnd   time.Time
	CancelAtPeriodEnd  bool
}

// BillingProvider is the Stripe (or test) billing surface.
// UpdateSubscriptionQuantity takes subscription_rid and the final quantity, never a delta.
type BillingProvider interface {
	EnsureCustomer(context.Context, BillingCustomerRequest) (string, error)
	CreateCheckoutSession(context.Context, BillingCheckoutRequest) (BillingSession, error)
	CreatePortalSession(context.Context, BillingPortalRequest) (BillingSession, error)
	UpdateSubscriptionQuantity(context.Context, string, int64) error
	GetSubscription(context.Context, string) (BillingProviderSubscription, error)
}
