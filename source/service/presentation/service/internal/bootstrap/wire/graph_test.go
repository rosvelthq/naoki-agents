package wire

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	yamlparser "naokiagents/service/adapters/naokifileparser/yaml"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
	"naokiagents/service/infrastructure/postgresql"
	"naokiagents/service/presentation/service/internal/bootstrap/composition"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
	"naokiagents/service/presentation/service/internal/bootstrap/llmregistry"
	"naokiagents/services/conversations"
	ecosystemmock "naokiagents/services/ecosystem/mock"
)

type graphConfig struct {
	agentic, sessions, chat, jobs        bool
	vcs, ecosystem, oauth                bool
	storage, mcpOAuth, supabase, billing bool
}

type graphGate func(graphConfig) bool

func alwaysRoot(graphConfig) bool      { return true }
func agenticRoot(c graphConfig) bool   { return c.agentic }
func sessionsRoot(c graphConfig) bool  { return c.sessions }
func chatRoot(c graphConfig) bool      { return c.chat }
func ecosystemRoot(c graphConfig) bool { return c.ecosystem }
func vcsRoot(c graphConfig) bool       { return c.vcs }
func oauthRoot(c graphConfig) bool     { return c.vcs && c.oauth }
func workspaceRoot(c graphConfig) bool { return c.vcs && c.ecosystem }
func pipelineRoot(c graphConfig) bool  { return c.jobs && workspaceRoot(c) }
func storageRoot(c graphConfig) bool   { return c.storage }
func mcpOAuthRoot(c graphConfig) bool  { return c.mcpOAuth }
func supabaseRoot(c graphConfig) bool  { return c.supabase }

type graphRootCheck struct {
	name  string
	check func(*testing.T, graphConfig, *di.Scope, *di.Scope)
}

// sql.OpenDB does not connect. A constructor requiring a non-nil *sql.DB gets
// one, but any attempted connection fails this test without opening a socket.
type graphSQLConnector struct{ t *testing.T }

func (c graphSQLConnector) Connect(context.Context) (driver.Conn, error) {
	c.t.Error("graph construction attempted a database connection")
	return nil, errors.New("graph test: database I/O forbidden")
}
func (c graphSQLConnector) Driver() driver.Driver { return graphSQLDriver{c} }

type graphSQLDriver struct{ connector graphSQLConnector }

func (d graphSQLDriver) Open(string) (driver.Conn, error) {
	return d.connector.Connect(context.Background())
}

func graphRoot[T any](enabled graphGate, scoped bool) graphRootCheck {
	typ := reflect.TypeFor[T]()
	name := graphTypeName(typ)
	return graphRootCheck{name: name, check: func(t *testing.T, cfg graphConfig, a, b *di.Scope) {
		t.Helper()
		// Factories use MustGet internally. Include the requested root in panic
		// diagnostics, rather than losing it in a constructor stack trace.
		defer func() {
			if p := recover(); p != nil {
				t.Errorf("expected root %s: constructor panic: %v", name, p)
			}
		}()
		first, errA := di.Get[T](a)
		second, errB := di.Get[T](b)
		if !enabled(cfg) {
			if !errors.Is(errA, di.ErrNotRegistered) || !errors.Is(errB, di.ErrNotRegistered) {
				t.Errorf("disabled root %s: want ErrNotRegistered in both orgs, got %v / %v", name, errA, errB)
			}
			return
		}
		if errA != nil || errB != nil {
			t.Errorf("expected root %s: org-a: %v; org-b: %v", name, errA, errB)
			return
		}
		va, vb := reflect.ValueOf(first), reflect.ValueOf(second)
		if !va.IsValid() || !vb.IsValid() || (va.Kind() == reflect.Pointer && (va.IsNil() || vb.IsNil())) {
			t.Errorf("expected root %s resolved to nil", name)
			return
		}
		// Stateless value implementations (e.g. NoopService) have no identity.
		// Every pointer-backed scoped root must be cached within its org only.
		if scoped && va.Kind() == reflect.Pointer {
			if va.Pointer() == vb.Pointer() {
				t.Errorf("scoped root %s shared between org-a and org-b", name)
			}
			again, err := di.Get[T](a)
			if err != nil || reflect.ValueOf(again).Pointer() != va.Pointer() {
				t.Errorf("scoped root %s not cached within org-a: %v", name, err)
			}
		}
	}}
}

func graphTypeName(typ reflect.Type) string {
	if typ.Kind() == reflect.Pointer {
		return "*" + graphTypeName(typ.Elem())
	}
	return typ.PkgPath() + "." + typ.Name()
}

func TestAPIDependencyGraph(t *testing.T) {
	// Constructors read live budgets and worker options through env; keep these
	// independent of a developer's process configuration. Never load a .env.
	for _, family := range []string{"CHAT", "SESSIONS", "AGENTIC"} {
		t.Setenv("INTERNAL__"+family+"__MAX_MINUTES_TIMEOUT", "10")
		t.Setenv("INTERNAL__"+family+"__MAX_MINUTES_LEASE", "15")
	}
	t.Setenv("PRESENTATION__WORKERS__EXECUTION__MAX_WALLCLOCK", "1h")
	t.Setenv("INTERNAL__LLM__PROVIDER", "mock")
	t.Setenv("INTERNAL__SMOKE__DISABLED", "false")
	t.Setenv("INTERNAL__SMOKE__NETWORK_MODE", "bridge")
	// Exercise independent flags, including the default-off agentic path.
	// The surrounding infra has VCS + ecosystem, as in a worker deployment.
	for mask := 0; mask < 16; mask++ {
		cfg := graphConfig{
			agentic: mask&1 != 0, sessions: mask&2 != 0,
			chat: mask&4 != 0, jobs: mask&8 != 0,
			vcs: true, ecosystem: true, oauth: true,
			storage: true, mcpOAuth: true, supabase: true, billing: true,
		}
		name := fmt.Sprintf("agentic=%t/sessions=%t/chat=%t/jobs=%t", cfg.agentic, cfg.sessions, cfg.chat, cfg.jobs)
		t.Run(name, func(t *testing.T) { checkAPIGraph(t, cfg) })
	}
	for _, tc := range []struct {
		name string
		cfg  graphConfig
	}{
		{"api_only", graphConfig{}},
		{"vcs_without_ecosystem", graphConfig{vcs: true, oauth: true, jobs: true}},
		{"ecosystem_without_vcs", graphConfig{ecosystem: true, jobs: true}},
		{"vcs_without_oauth", graphConfig{vcs: true, ecosystem: true, jobs: true}},
	} {
		t.Run(tc.name, func(t *testing.T) { checkAPIGraph(t, tc.cfg) })
	}
}

func checkAPIGraph(t *testing.T, cfg graphConfig) {
	t.Helper()
	if want := graphValidationError(cfg); want != "" {
		if err := graphBootstrapConfig(cfg).Validate(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Validate() error = %v, want %q", err, want)
		}
		return
	}
	if err := graphBootstrapConfig(cfg).Validate(); err != nil {
		t.Fatalf("valid graph configuration rejected: %v", err)
	}
	defer func() {
		if p := recover(); p != nil {
			t.Errorf("production registration path panicked: %v", p)
		}
	}()
	deps := newGraphFixture(t, cfg)
	a, b := deps.App.NewScope(), deps.App.NewScope()
	t.Cleanup(func() { _ = a.Close(); _ = b.Close() })
	di.MustGet[input.ScopeContext](a).SetOrganizationID("org-a")
	di.MustGet[input.ScopeContext](b).SetOrganizationID("org-b")
	for _, root := range expectedGraphRoots() {
		root.check(t, cfg, a, b)
	}
	if got := di.MustGet[input.CurrentOrganization](a).ID(); got != "org-a" {
		t.Errorf("org-a scope leaked organization: %q", got)
	}
	if got := di.MustGet[input.CurrentOrganization](b).ID(); got != "org-b" {
		t.Errorf("org-b scope leaked organization: %q", got)
	}
	if err := composition.SmokeResolve(deps.App); err != nil {
		t.Errorf("production SmokeResolve: %v", err)
	}
}

func graphValidationError(c graphConfig) string {
	if c.chat && !c.sessions {
		return "INTERNAL:CHAT:ENABLED requires INTERNAL:SESSIONS:ENABLED"
	}
	if c.agentic && !c.sessions {
		return "INTERNAL:AGENTIC:ENABLED requires INTERNAL:SESSIONS:ENABLED"
	}
	if c.ecosystem && !c.vcs {
		return "INTERNAL:POD:DRIVER (or INTERNAL:ENVIRONMENT:PROVIDER) requires EXTERNALS:GITHUB:APP:ID and EXTERNALS:GITHUB:PRIVATE_KEY"
	}
	return ""
}

func graphBootstrapConfig(c graphConfig) config.Config {
	cfg := config.Config{
		Chat:         config.ChatConfig{Enabled: c.chat},
		Sessions:     config.SessionsConfig{Enabled: c.sessions},
		Agentic:      config.AgenticConfig{Enabled: c.agentic},
		Environments: config.EnvironmentsConfig{},
	}
	if c.ecosystem {
		cfg.Environments.ProviderMode = "mock"
	}
	if c.vcs {
		cfg.GitHub.App.AppID = 1
		cfg.GitHub.App.PrivateKey = []byte("graph-test-key")
	}
	return cfg
}

func newGraphFixture(t *testing.T, c graphConfig) *dependencies.Dependencies {
	t.Helper()
	// Usage repositories validate both PG and DB at construction, so a typed
	// nil is insufficient. Supply the rejecting SQL connector above.
	db := sql.OpenDB(graphSQLConnector{t})
	t.Cleanup(func() { _ = db.Close() })
	pg := postgresql.New(db)
	// These infrastructure sentinels embed nil ports deliberately: constructors
	// may retain them, but calling any method panics instead of doing I/O.
	// Unlike typed nil interface values, the sentinels themselves are non-nil.
	platform := composition.PlatformRepos{
		Account:      struct{ output.AccountRepository }{},
		Organization: struct{ output.OrganizationRepository }{},
		OrgRole:      struct{ output.OrgRoleRepository }{},
		ProjectRole:  struct{ output.ProjectRoleRepository }{},
		OrgSubStatus: struct{ output.OrgSubStatusRepository }{},
		Naokifile:    struct{ output.NaokifileRepository }{},
		VCSInstallation: struct {
			output.VCSInstallationRepository
		}{},
		VCSRepository: struct{ output.VCSRepositoryRepository }{},
		RepoImageBuild: struct {
			output.RepoImageBuildRepository
		}{},
		Template:    struct{ output.TemplateRepository }{},
		JobQueue:    struct{ output.JobQueue }{},
		BillingPlan: struct{ output.BillingPlanRepository }{},
		BillingSubscription: struct {
			output.BillingSubscriptionRepository
		}{},
		BillingOverride: struct {
			output.BillingEntitlementOverrideRepository
		}{},
		BillingEvent: struct {
			output.BillingWebhookEventRepository
		}{},
		LLMOrgCredential: struct {
			output.LLMOrgCredentialRepository
		}{},
		LLMOrgModel: struct{ output.LLMOrgModelRepository }{},
		OrgRuntimeSettings: struct {
			output.OrgRuntimeSettingsRepository
		}{},
		LLMSpendLimit: struct{ output.LLMSpendLimitRepository }{},
		EnvironmentUsage: struct {
			output.EnvironmentUsageRepository
		}{},
		Thread: struct{ output.ThreadRepository }{},
	}
	// A zero registry constructs routing clients without loading credentials or
	// discovering remote providers. No LLM operation is executed by this test.
	llm := &llmregistry.Registry{}
	reg := composition.RegisterDeps{
		PG: pg, Platform: platform, LLMRegistry: llm, Logger: output.Discard,
		Conversations: struct{ conversations.Conversations }{},
		TxMgr:         struct{ output.TxManager }{},
		Broadcast:     struct{ interfaces.BroadcastService }{},
		JobDispatch:   struct{ interfaces.JobDispatchService }{},
		ImageBuilder:  struct{ output.ImageBuilder }{}, Parser: yamlparser.New(),
		PricingCatalog:       struct{ output.LLMPricingCatalog }{},
		BucketRepo:           struct{ output.BucketRepository }{},
		OrgLogoPointer:       struct{ output.OrganizationLogoPointer }{},
		AccountAvatarPointer: struct{ output.AccountAvatarPointer }{},
		BillingProvider:      struct{ output.BillingProvider }{},
		Subscriptions: struct {
			interfaces.SubscriptionsService
		}{},
		JobsEnabled: c.jobs, BillingEnabled: c.billing,
		BillingDefaultPlanCode: "free",
		Chat:                   composition.ChatConfig{Enabled: c.chat},
		Sessions:               composition.SessionsConfig{Enabled: c.sessions},
		Agentic:                composition.AgenticConfig{Enabled: c.agentic},
	}
	d := &dependencies.Dependencies{App: composition.NewApp()}
	t.Cleanup(func() { _ = d.App.Container().Close() })
	d.Infra.LLMRegistry, d.Infra.LLMPricing, d.Infra.Logger = llm, reg.PricingCatalog, reg.Logger
	if c.vcs {
		reg.VCSRegistry = struct{ output.VCSProviderRegistry }{}
		d.Infra.VCSRegistry = reg.VCSRegistry
	}
	if c.ecosystem {
		eco, err := ecosystemmock.New()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = eco.Close() })
		reg.Ecosystem, d.Infra.Ecosystem = eco, eco
	}
	if c.storage {
		reg.ObjectStorage = struct {
			interfaces.ObjectStorageService
		}{}
	}
	if c.mcpOAuth {
		reg.MCPOAuthClient = struct{ output.MCPOAuthClient }{}
		reg.MCPOAuthSigner = struct{ output.MCPOAuthStateSigner }{}
		reg.MCPEnabled = true
		reg.MCPProvider = struct{ output.MCPProvider }{}
	}
	if c.supabase {
		reg.SupabaseIntegrationRepository = struct {
			output.SupabaseIntegrationRepository
		}{}
		reg.SupabaseIntegrationService = struct {
			interfaces.SupabaseIntegrationService
		}{}
	}
	// Follow Bootstrap's order: WireInfra's RegisterAll, WireVCS, WireSlack,
	// then WireWorkers. Slack has no DI registrations.
	// WireInfra itself opens/pings SQL and loads live adapters, so only its
	// registration entry point is called with the infrastructure above.
	if err := composition.RegisterAll(d.App, reg); err != nil {
		t.Fatal(err)
	}
	d.Repos = dependencies.Repos{
		Account: platform.Account, Organization: platform.Organization,
		OrgRole: platform.OrgRole, ProjectRole: platform.ProjectRole, OrgSubStatus: platform.OrgSubStatus,
		Naokifile: platform.Naokifile, VCSInstallation: platform.VCSInstallation,
		VCSRepository: platform.VCSRepository, RepoImageBuild: platform.RepoImageBuild,
		Template: platform.Template, VCSUserIdentity: struct {
			output.VCSUserIdentityRepository
		}{},
	}
	d.Services.Broadcast, d.Services.JobDispatch = reg.Broadcast, reg.JobDispatch
	d.Services.SupabaseIntegration = reg.SupabaseIntegrationService
	d.Services.Subscriptions = reg.Subscriptions
	d.Infra.MCP = reg.MCPProvider
	cfg := graphBootstrapConfig(c)
	cfg.Billing.Enabled, cfg.MCP.Enabled = c.billing, c.mcpOAuth
	cfg.Jobs.Enabled = c.jobs
	cfg.Jobs.Eval.Workers = 1
	cfg.Jobs.Decomposition.Workers = 1
	cfg.Jobs.Execution.TotalCount = 1
	cfg.Jobs.NaokifileEval.Workers = 1
	cfg.Jobs.CodeReview.Enabled = true
	cfg.Jobs.CodeReview.Workers = 1
	cfg.Secrets.EnvironmentSessionSecret = "graph-test-session-secret"
	if c.oauth {
		// Dummy OAuth values create a local client; no authorization/exchange runs.
		cfg.GitHub.OAuth.ClientID = "graph-test"
		cfg.GitHub.OAuth.ClientSecret = "graph-test"
		cfg.GitHub.OAuth.RedirectURL = "https://example.invalid/callback"
		cfg.GitHub.OAuth.StateSecret = "graph-test-oauth-state-secret"
	}
	s := &state{pg: pg, logger: reg.Logger, txMgr: reg.TxMgr, jobQueueAll: platform.JobQueue, parser: reg.Parser, imgBuilder: reg.ImageBuilder}
	d.Config = cfg
	if err := WireVCS(cfg, d, s); err != nil {
		t.Fatal(err)
	}
	if err := WireSlack(cfg, d); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel() // stop the idle worker-activity flush loop; pool is never started
	if err := WireWorkers(cfg, d, s, ctx); err != nil {
		t.Fatal(err)
	}
	return d
}
