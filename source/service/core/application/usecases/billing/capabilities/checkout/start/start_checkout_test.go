package start_test

import (
	"context"
	"errors"
	"testing"

	billingcommand "naokiagents/service/core/application/errors/billingcommand"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	startcheckout "naokiagents/service/core/application/usecases/billing/capabilities/checkout/start"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/output"
)

const successURL = "https://app.example/billing/success"
const cancelURL = "https://app.example/billing/cancel"

func TestExecute_PerSeatUsesMemberCount(t *testing.T) {
	plans, subs, provider := paidFakes()
	orgs := &testutil.MockOrganizationRepository{
		GetByIDFn: func(context.Context, string) (*organization.Organization, error) {
			return &organization.Organization{ID: "org-1", Name: "Acme"}, nil
		},
		CountActiveMembersFn: func(context.Context, string) (int64, error) { return 4, nil },
	}
	uc := startcheckout.NewUseCase(currentorganization.New("org-1"), orgs, plans, subs, provider, successURL, cancelURL)
	resp, err := uc.Execute(context.Background(), startcheckout.Command{PlanCode: "pro", Interval: billing.IntervalMonth})
	if err != nil {
		t.Fatal(err)
	}
	if resp.CheckoutURL == "" {
		t.Fatal("missing url")
	}
	if provider.checkout.Quantity != 4 {
		t.Fatalf("qty = %d", provider.checkout.Quantity)
	}
}

func TestExecute_FlatQuantityOne(t *testing.T) {
	plans, subs, provider := paidFakes()
	plans.pkg.BillingMode = billing.BillingModeFlat
	orgs := orgRepo(3)
	uc := startcheckout.NewUseCase(currentorganization.New("org-1"), orgs, plans, subs, provider, successURL, cancelURL)
	if _, err := uc.Execute(context.Background(), startcheckout.Command{PlanCode: "pro", Interval: billing.IntervalMonth}); err != nil {
		t.Fatal(err)
	}
	if provider.checkout.Quantity != 1 {
		t.Fatalf("qty = %d", provider.checkout.Quantity)
	}
}

func TestExecute_RejectsFreePlan(t *testing.T) {
	plans, subs, provider := paidFakes()
	plans.pkg.Code = billing.DefaultPlanCode
	plans.pkg.PriceRID = ""
	uc := startcheckout.NewUseCase(currentorganization.New("org-1"), orgRepo(1), plans, subs, provider, successURL, cancelURL)
	_, err := uc.Execute(context.Background(), startcheckout.Command{PlanCode: "free", Interval: billing.IntervalMonth})
	if !errors.Is(err, billingcommand.ErrInvalidPlanSelection) {
		t.Fatalf("err = %v", err)
	}
}

func TestExecute_RejectsActiveStripeSub(t *testing.T) {
	plans, subs, provider := paidFakes()
	subs.sub.SubscriptionRID = "sub_live"
	subs.sub.Status = billing.SubscriptionActive
	uc := startcheckout.NewUseCase(currentorganization.New("org-1"), orgRepo(1), plans, subs, provider, successURL, cancelURL)
	_, err := uc.Execute(context.Background(), startcheckout.Command{PlanCode: "pro", Interval: billing.IntervalMonth})
	if !errors.Is(err, billingcommand.ErrSubscriptionManagedInPortal) {
		t.Fatalf("err = %v", err)
	}
}

func TestExecute_PersistsCustomerBeforeSession(t *testing.T) {
	plans, subs, provider := paidFakes()
	subs.sub.CustomerRID = ""
	uc := startcheckout.NewUseCase(currentorganization.New("org-1"), orgRepo(1), plans, subs, provider, successURL, cancelURL)
	if _, err := uc.Execute(context.Background(), startcheckout.Command{PlanCode: "pro", Interval: billing.IntervalMonth}); err != nil {
		t.Fatal(err)
	}
	if !subs.customerSet {
		t.Fatal("customer must be persisted before checkout")
	}
	if provider.checkout.CustomerRID != "cus_new" {
		t.Fatalf("checkout customer = %s", provider.checkout.CustomerRID)
	}
}

func TestExecute_RecoversGhostCustomer(t *testing.T) {
	plans, subs, provider := paidFakes()
	provider.checkoutErrOnce = output.ErrBillingCustomerMissing
	uc := startcheckout.NewUseCase(currentorganization.New("org-1"), orgRepo(1), plans, subs, provider, successURL, cancelURL)
	resp, err := uc.Execute(context.Background(), startcheckout.Command{PlanCode: "pro", Interval: billing.IntervalMonth})
	if err != nil {
		t.Fatal(err)
	}
	if resp.CheckoutURL == "" {
		t.Fatal("missing url")
	}
	if !subs.customerCleared {
		t.Fatal("ghost customer_rid must be cleared")
	}
	if !provider.ensureForceNew {
		t.Fatal("replacement customer must use ForceNew")
	}
	if provider.checkout.CustomerRID != "cus_recreated" {
		t.Fatalf("checkout customer = %s", provider.checkout.CustomerRID)
	}
	if provider.checkoutCalls != 2 {
		t.Fatalf("checkout calls = %d", provider.checkoutCalls)
	}
}

func orgRepo(n int64) *testutil.MockOrganizationRepository {
	return &testutil.MockOrganizationRepository{
		GetByIDFn: func(context.Context, string) (*organization.Organization, error) {
			return &organization.Organization{ID: "org-1", Name: "Acme"}, nil
		},
		CountActiveMembersFn: func(context.Context, string) (int64, error) { return n, nil },
	}
}

func paidFakes() (*fakePlans, *fakeSubs, *fakeProvider) {
	pkg := billing.Package{
		ID: "plan-pro", Code: "pro", Interval: billing.IntervalMonth,
		BillingMode: billing.BillingModePerSeat, Active: true, IsPublic: true, PriceRID: "price_pro",
	}
	return &fakePlans{pkg: &pkg}, &fakeSubs{sub: &billing.Subscription{
		OrganizationID: "org-1", Status: billing.SubscriptionActive, CustomerRID: "cus_1",
	}}, &fakeProvider{customerRID: "cus_new"}
}

type fakePlans struct{ pkg *billing.Package }

func (f *fakePlans) ListPublicActive(context.Context) ([]billing.Package, error) { return nil, nil }
func (f *fakePlans) GetByID(context.Context, string) (*billing.Package, error)   { return f.pkg, nil }
func (f *fakePlans) GetByCodeAndInterval(context.Context, string, billing.Interval) (*billing.Package, error) {
	return f.pkg, nil
}
func (f *fakePlans) GetByPriceRID(context.Context, string) (*billing.Package, error) {
	return f.pkg, nil
}

type fakeSubs struct {
	sub             *billing.Subscription
	customerSet     bool
	customerCleared bool
}

func (f *fakeSubs) EnsureFree(context.Context, string, string) (billing.Subscription, error) {
	return billing.Subscription{}, nil
}
func (f *fakeSubs) GetByOrganization(context.Context, string) (*billing.Subscription, error) {
	return f.sub, nil
}
func (f *fakeSubs) SetCustomerRID(context.Context, string, string) error {
	f.customerSet = true
	f.sub.CustomerRID = "cus_new"
	return nil
}
func (f *fakeSubs) ClearCustomerRID(_ context.Context, _ string) error {
	f.customerCleared = true
	f.sub.CustomerRID = ""
	return nil
}
func (f *fakeSubs) BindCheckout(context.Context, billing.CheckoutState) error { return nil }
func (f *fakeSubs) ApplyProviderState(context.Context, billing.ProviderSubscriptionState, billing.Package) error {
	return nil
}
func (f *fakeSubs) UpdateSeats(context.Context, string, int64) error { return nil }
func (f *fakeSubs) GetBySubscriptionRID(context.Context, string) (*billing.Subscription, error) {
	return f.sub, nil
}

type fakeProvider struct {
	customerRID     string
	checkout        output.BillingCheckoutRequest
	checkoutErr     error
	checkoutErrOnce error
	ensureForceNew  bool
	checkoutCalls   int
}

func (f *fakeProvider) EnsureCustomer(_ context.Context, req output.BillingCustomerRequest) (string, error) {
	f.ensureForceNew = req.ForceNew
	if req.ForceNew {
		return "cus_recreated", nil
	}
	return f.customerRID, nil
}
func (f *fakeProvider) CreateCheckoutSession(_ context.Context, req output.BillingCheckoutRequest) (output.BillingSession, error) {
	f.checkoutCalls++
	f.checkout = req
	if f.checkoutErrOnce != nil {
		err := f.checkoutErrOnce
		f.checkoutErrOnce = nil
		return output.BillingSession{}, err
	}
	if f.checkoutErr != nil {
		return output.BillingSession{}, f.checkoutErr
	}
	return output.BillingSession{URL: "https://checkout.stripe.com/c"}, nil
}
func (f *fakeProvider) CreatePortalSession(context.Context, output.BillingPortalRequest) (output.BillingSession, error) {
	return output.BillingSession{}, nil
}
func (f *fakeProvider) UpdateSubscriptionQuantity(context.Context, string, int64) error { return nil }
func (f *fakeProvider) GetSubscription(context.Context, string) (output.BillingProviderSubscription, error) {
	return output.BillingProviderSubscription{}, nil
}
