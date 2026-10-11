package entitlements_test

import (
	"context"
	"testing"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/billing/entitlements"
	"naokiagents/service/core/application/usecases/testutil"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/domain/mcpserver"
	"naokiagents/service/core/ports/output"
)

type fixture struct {
	free      billing.Package
	sub       billing.Subscription
	overrides map[billing.Feature]billing.Limit
	orgs      *testutil.MockOrganizationRepository
	projects  *testutil.MockProjectRepository
	links     *testutil.MockVCSRepositoryLinkRepository
	tickets   *testutil.MockTicketRepository
	threads   fakeThreads
	mcp       fakeMCP
}

func limited(t *testing.T, n int64) billing.Limit {
	t.Helper()
	l, err := billing.Limited(n)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	free := billing.Package{
		ID: "plan-free", Code: "free", Interval: billing.IntervalMonth,
		BillingMode: billing.BillingModeFlat, Name: "Free", Active: true,
		Limits: billing.Limits{
			Seats: limited(t, 1), Projects: limited(t, 1), Repositories: limited(t, 1),
			Tickets: limited(t, 50), ThreadsPerTicket: limited(t, 3), MCPServers: limited(t, 2),
		},
	}
	return &fixture{
		free: free,
		sub: billing.Subscription{
			OrganizationID: "org-1", Package: free, Status: billing.SubscriptionActive, Seats: 1,
		},
		overrides: map[billing.Feature]billing.Limit{},
		orgs:      &testutil.MockOrganizationRepository{},
		projects:  &testutil.MockProjectRepository{},
		links:     &testutil.MockVCSRepositoryLinkRepository{},
		tickets:   &testutil.MockTicketRepository{},
	}
}

func newEnabledService(t *testing.T, current int64) interfaces.EntitlementsService {
	t.Helper()
	f := newFixture(t)
	f.orgs.CountActiveMembersFn = func(context.Context, string) (int64, error) { return current, nil }
	f.projects.CountByOrganizationFn = func(context.Context, string) (int64, error) { return current, nil }
	f.links.CountByOrganizationFn = func(context.Context, string) (int64, error) { return current, nil }
	f.tickets.CountByOrganizationFn = func(context.Context, string) (int64, error) { return current, nil }
	f.threads.n = current
	f.mcp.n = current
	return f.service()
}

func (f *fixture) service() interfaces.EntitlementsService {
	return entitlements.NewService(
		true, "free",
		fakePlans{pkg: &f.free},
		fakeSubs{sub: &f.sub},
		fakeOverrides{values: f.overrides},
		f.orgs, f.projects, f.links, f.tickets, f.threads, f.mcp, fakeCredentials{}, fakeEnvUsage{},
	)
}

type fakePlans struct{ pkg *billing.Package }

func (f fakePlans) ListPublicActive(context.Context) ([]billing.Package, error) { return nil, nil }
func (f fakePlans) GetByID(context.Context, string) (*billing.Package, error)   { return f.pkg, nil }
func (f fakePlans) GetByCodeAndInterval(context.Context, string, billing.Interval) (*billing.Package, error) {
	return f.pkg, nil
}
func (f fakePlans) GetByPriceRID(context.Context, string) (*billing.Package, error) { return nil, nil }

type fakeSubs struct{ sub *billing.Subscription }

func (f fakeSubs) EnsureFree(context.Context, string, string) (billing.Subscription, error) {
	return *f.sub, nil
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

type fakeOverrides struct {
	values map[billing.Feature]billing.Limit
}

func (f fakeOverrides) ListByOrganization(context.Context, string) (map[billing.Feature]billing.Limit, error) {
	return f.values, nil
}

type fakeThreads struct{ n int64 }

func (f fakeThreads) CountNonSystemByTicket(context.Context, string, string) (int64, error) {
	return f.n, nil
}

func (f fakeThreads) LastActivityByTickets(context.Context, string, []string) (map[string]time.Time, error) {
	return nil, nil
}

type fakeMCP struct{ n int64 }

func (f fakeMCP) ListAll(context.Context) ([]mcpserver.MCPServer, error) { return nil, nil }
func (f fakeMCP) ListForProject(context.Context, string) ([]mcpserver.MCPServer, error) {
	return nil, nil
}
func (f fakeMCP) ListOrgScoped(context.Context) ([]mcpserver.MCPServer, error) { return nil, nil }
func (f fakeMCP) GetByName(context.Context, string) (*mcpserver.MCPServer, error) {
	return nil, nil
}
func (f fakeMCP) ResolveHeaders(context.Context, string) (map[string]string, error) { return nil, nil }
func (f fakeMCP) Upsert(context.Context, mcpserver.MCPServer) error                 { return nil }
func (f fakeMCP) Delete(context.Context, string) error                              { return nil }
func (f fakeMCP) LinkProject(context.Context, string, string) error                 { return nil }
func (f fakeMCP) UnlinkProject(context.Context, string, string) error               { return nil }
func (f fakeMCP) ProjectIDsFor(context.Context, string) ([]string, error)           { return nil, nil }
func (f fakeMCP) CountByOrganization(context.Context, string) (int64, error)        { return f.n, nil }

var _ output.MCPServerRepository = fakeMCP{}
var _ output.ThreadRepository = fakeThreads{}
var _ output.BillingPlanRepository = fakePlans{}
var _ output.BillingSubscriptionRepository = fakeSubs{}
var _ output.BillingEntitlementOverrideRepository = fakeOverrides{}

type fakeCredentials struct {
	output.LLMOrgCredentialRepository
	n int64
}

func (f fakeCredentials) CountByOrganization(context.Context, string) (int64, error) { return f.n, nil }

type fakeEnvUsage struct {
	output.EnvironmentUsageRepository
}

func (fakeEnvUsage) PreviewUsage(context.Context, string, string, time.Time, time.Time) (output.EnvironmentUsage, error) {
	return output.EnvironmentUsage{ConcurrentCPUMillis: 1500, VCPUSeconds: 7200}, nil
}
