package output

import (
	"context"
)

type BillingCustomerRequest struct {
	OrganizationID   string
	OrganizationName string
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

// BillingProvider is the Stripe (or test) billing surface.
// UpdateSubscriptionQuantity takes subscription_rid and the final quantity, never a delta.
type BillingProvider interface {
	EnsureCustomer(context.Context, BillingCustomerRequest) (string, error)
	CreateCheckoutSession(context.Context, BillingCheckoutRequest) (BillingSession, error)
	CreatePortalSession(context.Context, BillingPortalRequest) (BillingSession, error)
	UpdateSubscriptionQuantity(context.Context, string, int64) error
}
