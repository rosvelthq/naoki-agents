package start_test

import (
	"context"
	"errors"
	"testing"

	billingcommand "naokiagents/service/core/application/errors/billingcommand"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	startportal "naokiagents/service/core/application/usecases/billing/capabilities/portal/start"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/ports/output"
)

func TestExecute_ReturnsPortalURL(t *testing.T) {
	uc := startportal.NewUseCase(currentorganization.New("org-1"), &fakeSubs{sub: &billing.Subscription{CustomerRID: "cus_1"}}, &fakeProvider{}, "https://app.example/billing")
	resp, err := uc.Execute(context.Background(), startportal.Command{})
	if err != nil {
		t.Fatal(err)
	}
	if resp.PortalURL != "https://billing.stripe.com/p" {
		t.Fatalf("%q", resp.PortalURL)
	}
}

func TestExecute_NoCustomer(t *testing.T) {
	uc := startportal.NewUseCase(currentorganization.New("org-1"), &fakeSubs{sub: &billing.Subscription{}}, &fakeProvider{}, "https://app.example/billing")
	_, err := uc.Execute(context.Background(), startportal.Command{})
	if !errors.Is(err, billingcommand.ErrCustomerNotProvisioned) {
		t.Fatalf("err = %v", err)
	}
}

type fakeSubs struct{ sub *billing.Subscription }

func (f *fakeSubs) EnsureFree(context.Context, string, string) (billing.Subscription, error) {
	return billing.Subscription{}, nil
}
func (f *fakeSubs) GetByOrganization(context.Context, string) (*billing.Subscription, error) {
	return f.sub, nil
}
func (f *fakeSubs) SetCustomerRID(context.Context, string, string) error { return nil }
func (f *fakeSubs) ClearCustomerRID(context.Context, string) error       { return nil }
func (f *fakeSubs) BindCheckout(context.Context, billing.CheckoutState) error {
	return nil
}
func (f *fakeSubs) ApplyProviderState(context.Context, billing.ProviderSubscriptionState, billing.Package) error {
	return nil
}
func (f *fakeSubs) UpdateSeats(context.Context, string, int64) error { return nil }
func (f *fakeSubs) GetBySubscriptionRID(context.Context, string) (*billing.Subscription, error) {
	return f.sub, nil
}

type fakeProvider struct{}

func (fakeProvider) EnsureCustomer(context.Context, output.BillingCustomerRequest) (string, error) {
	return "", nil
}
func (fakeProvider) CreateCheckoutSession(context.Context, output.BillingCheckoutRequest) (output.BillingSession, error) {
	return output.BillingSession{}, nil
}
func (fakeProvider) CreatePortalSession(context.Context, output.BillingPortalRequest) (output.BillingSession, error) {
	return output.BillingSession{URL: "https://billing.stripe.com/p"}, nil
}
func (fakeProvider) UpdateSubscriptionQuantity(context.Context, string, int64) error { return nil }
func (fakeProvider) GetSubscription(context.Context, string) (output.BillingProviderSubscription, error) {
	return output.BillingProviderSubscription{}, nil
}
