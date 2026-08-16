package apply_test

import (
	"context"
	"errors"
	"testing"

	billingcommand "naokiagents/service/core/application/errors/billingcommand"
	applyseatsync "naokiagents/service/core/application/usecases/billing/capabilities/seatsync/apply"
	"naokiagents/service/core/domain/billing"
)

func TestExecute_CallsSyncSeats(t *testing.T) {
	subs := &fakeSubs{}
	uc := applyseatsync.NewUseCase(subs)
	if _, err := uc.Execute(context.Background(), applyseatsync.Command{OrganizationID: "org-1"}); err != nil {
		t.Fatal(err)
	}
	if subs.orgID != "org-1" {
		t.Fatalf("org = %q", subs.orgID)
	}
}

func TestExecute_RequiresOrg(t *testing.T) {
	uc := applyseatsync.NewUseCase(&fakeSubs{})
	_, err := uc.Execute(context.Background(), applyseatsync.Command{})
	if !errors.Is(err, billingcommand.ErrOrganizationIDRequired) {
		t.Fatalf("err = %v", err)
	}
}

type fakeSubs struct{ orgID string }

func (f *fakeSubs) EnsureForOrganization(context.Context, string) (billing.Subscription, error) {
	return billing.Subscription{}, nil
}
func (f *fakeSubs) ApplyCheckoutState(context.Context, billing.CheckoutState) error { return nil }
func (f *fakeSubs) ApplyProviderState(context.Context, billing.ProviderSubscriptionState) error {
	return nil
}
func (f *fakeSubs) QueueSeatSync(context.Context, string) error { return nil }
func (f *fakeSubs) SyncSeats(_ context.Context, organizationID string) error {
	f.orgID = organizationID
	return nil
}
