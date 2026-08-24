package subscriptions

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
)

func TestNewService_PanicsWithoutDeps(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	NewService(false, "free", nil, nil, nil, nil, nil)
}

func TestNewService_PanicsWithoutPlanCode(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	NewService(false, "", fakePlans{}, &fakeSubs{}, &testutil.MockOrganizationRepository{}, &fakeProvider{}, &fakeDispatch{})
}

func newTestService(enabled bool, plans fakePlans, subs *fakeSubs, orgs *testutil.MockOrganizationRepository, provider output.BillingProvider, dispatch *fakeDispatch) *Service {
	if orgs == nil {
		orgs = &testutil.MockOrganizationRepository{
			CountActiveMembersFn: func(context.Context, string) (int64, error) { return 2, nil },
		}
	}
	if dispatch == nil {
		dispatch = &fakeDispatch{}
	}
	if provider == nil {
		provider = &fakeProvider{}
	}
	return NewService(enabled, "free", plans, subs, orgs, provider, dispatch).(*Service)
}

type fakePlans struct {
	pkg     *billing.Package
	byPrice map[string]*billing.Package
}

func (f fakePlans) ListPublicActive(context.Context) ([]billing.Package, error) { return nil, nil }
func (f fakePlans) GetByID(context.Context, string) (*billing.Package, error)   { return f.pkg, nil }
func (f fakePlans) GetByCodeAndInterval(context.Context, string, billing.Interval) (*billing.Package, error) {
	return f.pkg, nil
}
func (f fakePlans) GetByPriceRID(_ context.Context, priceRID string) (*billing.Package, error) {
	if f.byPrice != nil {
		return f.byPrice[priceRID], nil
	}
	return nil, nil
}

type fakeSubs struct {
	ensured        billing.Subscription
	planID         string
	bound          *billing.CheckoutState
	applied        *billing.ProviderSubscriptionState
	appliedPkg     *billing.Package
	updatedSeats   int64
	updateSeatsErr error
	bindErr        error
	applyErr       error
}

func (f *fakeSubs) EnsureFree(_ context.Context, organizationID, freePlanID string) (billing.Subscription, error) {
	f.planID = freePlanID
	f.ensured.OrganizationID = organizationID
	return f.ensured, nil
}
func (f *fakeSubs) GetByOrganization(context.Context, string) (*billing.Subscription, error) {
	s := f.ensured
	return &s, nil
}
func (f *fakeSubs) SetCustomerRID(context.Context, string, string) error { return nil }
func (f *fakeSubs) ClearCustomerRID(context.Context, string) error       { return nil }
func (f *fakeSubs) BindCheckout(_ context.Context, state billing.CheckoutState) error {
	f.bound = &state
	return f.bindErr
}
func (f *fakeSubs) ApplyProviderState(_ context.Context, state billing.ProviderSubscriptionState, pkg billing.Package) error {
	f.applied = &state
	f.appliedPkg = &pkg
	return f.applyErr
}
func (f *fakeSubs) UpdateSeats(_ context.Context, _ string, seats int64) error {
	f.updatedSeats = seats
	return f.updateSeatsErr
}
func (f *fakeSubs) GetBySubscriptionRID(context.Context, string) (*billing.Subscription, error) {
	s := f.ensured
	return &s, nil
}

type fakeProvider struct {
	quantity    int64
	quantityRID string
	err         error
	snap        output.BillingProviderSubscription
	getSubErr   error
}

func (f *fakeProvider) EnsureCustomer(context.Context, output.BillingCustomerRequest) (string, error) {
	return "cus_1", nil
}
func (f *fakeProvider) CreateCheckoutSession(context.Context, output.BillingCheckoutRequest) (output.BillingSession, error) {
	return output.BillingSession{URL: "https://checkout.stripe.com/c"}, nil
}
func (f *fakeProvider) CreatePortalSession(context.Context, output.BillingPortalRequest) (output.BillingSession, error) {
	return output.BillingSession{URL: "https://billing.stripe.com/p"}, nil
}
func (f *fakeProvider) UpdateSubscriptionQuantity(_ context.Context, subscriptionRID string, quantity int64) error {
	f.quantityRID = subscriptionRID
	f.quantity = quantity
	return f.err
}
func (f *fakeProvider) GetSubscription(context.Context, string) (output.BillingProviderSubscription, error) {
	if f.getSubErr != nil {
		return output.BillingProviderSubscription{}, f.getSubErr
	}
	if f.snap.SubscriptionRID != "" {
		return f.snap, nil
	}
	now := time.Now().UTC()
	return output.BillingProviderSubscription{
		OrganizationID:     "org-1",
		CustomerRID:        "cus_1",
		SubscriptionRID:    "sub_1",
		PriceRID:           "price_pro",
		Status:             "active",
		Seats:              1,
		CurrentPeriodStart: now,
		CurrentPeriodEnd:   now.Add(24 * time.Hour),
	}, nil
}

type fakeDispatch struct {
	reqs []interfaces.JobEnqueueRequest
	err  error
}

func (f *fakeDispatch) Enqueue(_ context.Context, reqs ...interfaces.JobEnqueueRequest) ([]job.Job, error) {
	f.reqs = append(f.reqs, reqs...)
	return nil, f.err
}

func freePkg() billing.Package {
	return billing.Package{ID: "plan-free", Code: "free", Interval: billing.IntervalMonth, BillingMode: billing.BillingModeFlat, Active: true}
}

func proPerSeat() billing.Package {
	return billing.Package{
		ID: "plan-pro", Code: "pro", Interval: billing.IntervalMonth,
		BillingMode: billing.BillingModePerSeat, Active: true, IsPublic: true, PriceRID: "price_pro",
	}
}
