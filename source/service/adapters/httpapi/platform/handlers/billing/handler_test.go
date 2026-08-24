package billing_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	billinghttp "naokiagents/service/adapters/httpapi/platform/handlers/billing"
	"naokiagents/service/adapters/httpapi/platform/internal/testorgscope"
	"naokiagents/service/core/application/interfaces"
	startcheckout "naokiagents/service/core/application/usecases/billing/capabilities/checkout/start"
	startportal "naokiagents/service/core/application/usecases/billing/capabilities/portal/start"
	getentitlement "naokiagents/service/core/application/usecases/billing/resources/entitlements/get"
	listplans "naokiagents/service/core/application/usecases/billing/resources/plans/list"
	getsubscription "naokiagents/service/core/application/usecases/billing/resources/subscriptions/get"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/organization"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

func TestListPlans_OmitsRemoteIDs(t *testing.T) {
	uc := listplans.NewUseCase(fakePlans{plans: []billing.Package{{
		Code: "pro", Interval: billing.IntervalMonth, BillingMode: billing.BillingModePerSeat,
		Name: "Pro", ProductRID: "prod_secret", PriceRID: "price_secret",
		UnitAmountCents: 9900, Currency: "usd", IsPublic: true, Active: true,
		Limits: billing.Limits{Seats: mustLimited(t, 10), Projects: billing.Unlimited()},
	}}})
	h := billinghttp.NewHandler(uc, nil, nil, "")
	rec := httptest.NewRecorder()
	h.ListPlans(rec, httptest.NewRequest(http.MethodGet, "/v1/billing/plans", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, secret := range []string{"prod_secret", "price_secret", "product_rid", "price_rid"} {
		if strings.Contains(body, secret) {
			t.Fatalf("response leaked %q: %s", secret, body)
		}
	}
}

func TestListPlans_NilUseCaseIs404(t *testing.T) {
	h := billinghttp.NewHandler(nil, nil, nil, "")
	rec := httptest.NewRecorder()
	h.ListPlans(rec, httptest.NewRequest(http.MethodGet, "/v1/billing/plans", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d", rec.Code)
	}
}

func TestGetEntitlements_OmitsRemoteIDs(t *testing.T) {
	h := billinghttp.NewHandler(nil, nil, nil, "")
	req := withBillingScope(httptest.NewRequest(http.MethodGet, "/v1/billing/entitlements", nil), "org-1")
	rec := httptest.NewRecorder()
	h.GetEntitlements(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, secret := range []string{"prod_x", "price_x", "cus_x", "sub_x", "product_rid", "price_rid", "customer_rid", "subscription_rid"} {
		if strings.Contains(body, secret) {
			t.Fatalf("response leaked %q: %s", secret, body)
		}
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	values := payload["values"].(map[string]any)
	threads := values["threads_per_ticket"].(map[string]any)
	if threads["current"] != nil {
		t.Fatalf("threads current = %+v", threads["current"])
	}
}

func TestStartCheckout_ReturnsURL(t *testing.T) {
	h := billinghttp.NewHandler(nil, nil, nil, "")
	req := withCheckoutScope(httptest.NewRequest(http.MethodPost, "/v1/billing/checkout", strings.NewReader(`{"plan_code":"pro","interval":"month"}`)), "org-1")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.StartCheckout(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var payload map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["checkout_url"] != "https://checkout.stripe.com/mock" {
		t.Fatalf("url = %q", payload["checkout_url"])
	}
}

func TestStartPortal_ReturnsURL(t *testing.T) {
	h := billinghttp.NewHandler(nil, nil, nil, "")
	req := withPortalScope(httptest.NewRequest(http.MethodPost, "/v1/billing/portal", nil), "org-1")
	rec := httptest.NewRecorder()
	h.StartPortal(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	var payload map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["portal_url"] != "https://billing.stripe.com/mock" {
		t.Fatalf("url = %q", payload["portal_url"])
	}
}

func TestGetSubscription_OmitsRemoteIDs(t *testing.T) {
	h := billinghttp.NewHandler(nil, nil, nil, "")
	req := withBillingScope(httptest.NewRequest(http.MethodGet, "/v1/billing/subscription", nil), "org-1")
	rec := httptest.NewRecorder()
	h.GetSubscription(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body=%s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, secret := range []string{"cus_x", "sub_x", "customer_rid", "subscription_rid", "prod_x", "price_x"} {
		if strings.Contains(body, secret) {
			t.Fatalf("response leaked %q: %s", secret, body)
		}
	}
}

func withCheckoutScope(req *http.Request, orgID string) *http.Request {
	f := testorgscope.New()
	di.AddScoped(f.Builder(), func(r di.Resolver) (*startcheckout.UseCase, error) {
		pkg := billing.Package{
			Code: "pro", Interval: billing.IntervalMonth, BillingMode: billing.BillingModeFlat,
			Active: true, IsPublic: true, PriceRID: "price_pro",
		}
		return startcheckout.NewUseCase(
			di.MustGet[input.CurrentOrganization](r),
			&testutil.MockOrganizationRepository{
				GetByIDFn: func(context.Context, string) (*organization.Organization, error) {
					return &organization.Organization{ID: orgID, Name: "Acme"}, nil
				},
				CountActiveMembersFn: func(context.Context, string) (int64, error) { return 1, nil },
			},
			fakePlans{plans: []billing.Package{pkg}},
			fakeSubs{sub: &billing.Subscription{OrganizationID: orgID, Status: billing.SubscriptionActive, CustomerRID: "cus_1"}},
			&fakeBillingProvider{checkoutURL: "https://checkout.stripe.com/mock"},
			"https://app.example/success",
			"https://app.example/cancel",
		), nil
	})
	return req.WithContext(f.BindOrg(req.Context(), orgID))
}

func withPortalScope(req *http.Request, orgID string) *http.Request {
	f := testorgscope.New()
	di.AddScoped(f.Builder(), func(r di.Resolver) (*startportal.UseCase, error) {
		return startportal.NewUseCase(
			di.MustGet[input.CurrentOrganization](r),
			fakeSubs{sub: &billing.Subscription{OrganizationID: orgID, Status: billing.SubscriptionActive, CustomerRID: "cus_1"}},
			&fakeBillingProvider{portalURL: "https://billing.stripe.com/mock"},
			"https://app.example/billing",
		), nil
	})
	return req.WithContext(f.BindOrg(req.Context(), orgID))
}

func withBillingScope(req *http.Request, orgID string) *http.Request {
	f := testorgscope.New()
	di.AddScoped(f.Builder(), func(r di.Resolver) (*getentitlement.UseCase, error) {
		return getentitlement.NewUseCase(fakeEntitlements{snap: sampleSnapshot()}, di.MustGet[input.CurrentOrganization](r)), nil
	})
	di.AddScoped(f.Builder(), func(r di.Resolver) (*getsubscription.UseCase, error) {
		return getsubscription.NewUseCase(fakeSubs{sub: &billing.Subscription{
			OrganizationID: orgID, Status: billing.SubscriptionActive, Seats: 1,
			CustomerRID: "cus_x", SubscriptionRID: "sub_x",
			Package: billing.Package{Code: "free", Interval: billing.IntervalMonth, ProductRID: "prod_x", PriceRID: "price_x"},
		}}, di.MustGet[input.CurrentOrganization](r)), nil
	})
	return req.WithContext(f.BindOrg(req.Context(), orgID))
}

func mustLimited(t *testing.T, n int64) billing.Limit {
	t.Helper()
	l, err := billing.Limited(n)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func sampleSnapshot() interfaces.EntitlementsSnapshot {
	current := int64(1)
	lim1, _ := billing.Limited(1)
	lim50, _ := billing.Limited(50)
	lim3, _ := billing.Limited(3)
	lim2, _ := billing.Limited(2)
	return interfaces.EntitlementsSnapshot{
		Package:      billing.Package{Code: "free", Interval: billing.IntervalMonth, Name: "Free", ProductRID: "prod_x", PriceRID: "price_x"},
		Subscription: billing.Subscription{Status: billing.SubscriptionActive, CustomerRID: "cus_x", SubscriptionRID: "sub_x"},
		Values: map[billing.Feature]interfaces.EntitlementValue{
			billing.FeatureSeats:            {Limit: lim1, Current: &current},
			billing.FeatureProjects:         {Limit: lim1, Current: &current},
			billing.FeatureRepositories:     {Limit: lim1, Current: &current},
			billing.FeatureTickets:          {Limit: lim50, Current: &current},
			billing.FeatureThreadsPerTicket: {Limit: lim3},
			billing.FeatureMCPServers:       {Limit: lim2, Current: &current},
		},
	}
}

type fakePlans struct{ plans []billing.Package }

func (f fakePlans) ListPublicActive(context.Context) ([]billing.Package, error) { return f.plans, nil }
func (f fakePlans) GetByID(context.Context, string) (*billing.Package, error)   { return nil, nil }
func (f fakePlans) GetByCodeAndInterval(_ context.Context, code string, interval billing.Interval) (*billing.Package, error) {
	for i := range f.plans {
		if f.plans[i].Code == code && f.plans[i].Interval == interval {
			p := f.plans[i]
			return &p, nil
		}
	}
	return nil, nil
}
func (f fakePlans) GetByPriceRID(context.Context, string) (*billing.Package, error) { return nil, nil }

type fakeEntitlements struct {
	snap interfaces.EntitlementsSnapshot
}

func (f fakeEntitlements) Snapshot(context.Context, string) (interfaces.EntitlementsSnapshot, error) {
	return f.snap, nil
}
func (f fakeEntitlements) Check(context.Context, interfaces.EntitlementCheck) error { return nil }
func (f fakeEntitlements) CheckWithinQuota(context.Context, string) error           { return nil }

type fakeSubs struct{ sub *billing.Subscription }

func (f fakeSubs) EnsureFree(context.Context, string, string) (billing.Subscription, error) {
	return billing.Subscription{}, nil
}
func (f fakeSubs) GetByOrganization(context.Context, string) (*billing.Subscription, error) {
	return f.sub, nil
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

type fakeBillingProvider struct {
	checkoutURL string
	portalURL   string
}

func (f *fakeBillingProvider) EnsureCustomer(context.Context, output.BillingCustomerRequest) (string, error) {
	return "cus_1", nil
}
func (f *fakeBillingProvider) CreateCheckoutSession(context.Context, output.BillingCheckoutRequest) (output.BillingSession, error) {
	return output.BillingSession{URL: f.checkoutURL}, nil
}
func (f *fakeBillingProvider) CreatePortalSession(context.Context, output.BillingPortalRequest) (output.BillingSession, error) {
	return output.BillingSession{URL: f.portalURL}, nil
}
func (f *fakeBillingProvider) UpdateSubscriptionQuantity(context.Context, string, int64) error {
	return nil
}
func (f *fakeBillingProvider) GetSubscription(context.Context, string) (output.BillingProviderSubscription, error) {
	return output.BillingProviderSubscription{}, nil
}
