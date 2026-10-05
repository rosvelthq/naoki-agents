package get_test

import (
	"context"
	"testing"

	currentorganization "naokiagents/service/core/application/services/currentorganization"
	getsubscription "naokiagents/service/core/application/usecases/billing/resources/subscriptions/get"
	"naokiagents/service/core/domain/billing"
)

type fakeSubs struct {
	sub *billing.Subscription
	err error
}

func (f fakeSubs) EnsureFree(context.Context, string, string) (billing.Subscription, error) {
	return billing.Subscription{}, nil
}
func (f fakeSubs) GetByOrganization(context.Context, string) (*billing.Subscription, error) {
	return f.sub, f.err
}
func (f fakeSubs) SetCustomerRID(context.Context, string, string) error { return nil }
func (f fakeSubs) ClearCustomerRID(context.Context, string) error       { return nil }
func (f fakeSubs) BindCheckout(context.Context, billing.CheckoutState) error {
	return nil
}
func (f fakeSubs) ApplyProviderState(context.Context, billing.ProviderSubscriptionState, billing.Package) error {
	return nil
}
func (f fakeSubs) UpdateSeats(context.Context, string, int64) error { return nil }
func (f fakeSubs) GetBySubscriptionRID(context.Context, string) (*billing.Subscription, error) {
	return f.sub, nil
}

func TestExecute_ReturnsSubscription(t *testing.T) {
	uc := getsubscription.NewUseCase(
		fakeSubs{sub: &billing.Subscription{OrganizationID: "org-1", Status: billing.SubscriptionActive}},
		currentorganization.New("org-1"),
	)
	resp, err := uc.Execute(context.Background(), getsubscription.Command{})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Subscription.OrganizationID != "org-1" {
		t.Fatalf("%+v", resp.Subscription)
	}
}

func TestExecute_MissingIsInternal(t *testing.T) {
	uc := getsubscription.NewUseCase(fakeSubs{}, currentorganization.New("org-1"))
	_, err := uc.Execute(context.Background(), getsubscription.Command{})
	if err == nil {
		t.Fatal("expected error")
	}
}
