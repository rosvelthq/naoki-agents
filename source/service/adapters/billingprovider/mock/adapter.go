package mock

import (
	"context"
	"sync"
	"time"

	"naokiagents/service/core/ports/output"
)

type Call struct {
	Method string
	Args   []any
}

type Adapter struct {
	mu sync.Mutex

	CustomerRID  string
	CheckoutURL  string
	PortalURL    string
	Subscription output.BillingProviderSubscription
	EnsureErr    error
	CheckoutErr  error
	PortalErr    error
	QuantityErr  error
	GetSubErr    error

	Calls []Call
}

func New() *Adapter {
	return &Adapter{
		CheckoutURL: "https://checkout.stripe.com/mock",
		PortalURL:   "https://billing.stripe.com/mock",
	}
}

var _ output.BillingProvider = (*Adapter)(nil)

func (a *Adapter) record(method string, args ...any) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.Calls = append(a.Calls, Call{Method: method, Args: args})
}

func (a *Adapter) EnsureCustomer(_ context.Context, req output.BillingCustomerRequest) (string, error) {
	a.record("EnsureCustomer", req)
	if a.EnsureErr != nil {
		return "", a.EnsureErr
	}
	if a.CustomerRID != "" {
		return a.CustomerRID, nil
	}
	if req.OrganizationID != "" {
		return "cus_mock_" + req.OrganizationID, nil
	}
	return "cus_mock", nil
}

func (a *Adapter) CreateCheckoutSession(_ context.Context, req output.BillingCheckoutRequest) (output.BillingSession, error) {
	a.record("CreateCheckoutSession", req)
	if a.CheckoutErr != nil {
		return output.BillingSession{}, a.CheckoutErr
	}
	return output.BillingSession{URL: a.CheckoutURL}, nil
}

func (a *Adapter) CreatePortalSession(_ context.Context, req output.BillingPortalRequest) (output.BillingSession, error) {
	a.record("CreatePortalSession", req)
	if a.PortalErr != nil {
		return output.BillingSession{}, a.PortalErr
	}
	return output.BillingSession{URL: a.PortalURL}, nil
}

func (a *Adapter) UpdateSubscriptionQuantity(_ context.Context, subscriptionRID string, quantity int64) error {
	a.record("UpdateSubscriptionQuantity", subscriptionRID, quantity)
	return a.QuantityErr
}

func (a *Adapter) GetSubscription(_ context.Context, subscriptionRID string) (output.BillingProviderSubscription, error) {
	a.record("GetSubscription", subscriptionRID)
	if a.GetSubErr != nil {
		return output.BillingProviderSubscription{}, a.GetSubErr
	}
	if a.Subscription.SubscriptionRID != "" {
		return a.Subscription, nil
	}
	now := time.Now().UTC()
	return output.BillingProviderSubscription{
		OrganizationID:     "org_mock",
		CustomerRID:        "cus_mock",
		SubscriptionRID:    subscriptionRID,
		PriceRID:           "price_mock",
		Status:             "active",
		Seats:              1,
		CurrentPeriodStart: now,
		CurrentPeriodEnd:   now.Add(24 * time.Hour),
	}, nil
}
