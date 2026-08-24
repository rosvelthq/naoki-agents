package noop

import (
	"context"
	"errors"

	"naokiagents/service/core/ports/output"
)

var ErrDisabled = errors.New("billing provider disabled")

type Adapter struct{}

func New() *Adapter { return &Adapter{} }

var _ output.BillingProvider = (*Adapter)(nil)

func (Adapter) EnsureCustomer(context.Context, output.BillingCustomerRequest) (string, error) {
	return "", ErrDisabled
}

func (Adapter) CreateCheckoutSession(context.Context, output.BillingCheckoutRequest) (output.BillingSession, error) {
	return output.BillingSession{}, ErrDisabled
}

func (Adapter) CreatePortalSession(context.Context, output.BillingPortalRequest) (output.BillingSession, error) {
	return output.BillingSession{}, ErrDisabled
}

func (Adapter) UpdateSubscriptionQuantity(context.Context, string, int64) error {
	return ErrDisabled
}

func (Adapter) GetSubscription(context.Context, string) (output.BillingProviderSubscription, error) {
	return output.BillingProviderSubscription{}, ErrDisabled
}
