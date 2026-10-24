package wire

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"naokiagents/service/adapters/authprovider/supabase"
	billingmock "naokiagents/service/adapters/billingprovider/mock"
	billingnoop "naokiagents/service/adapters/billingprovider/noop"
	stripebilling "naokiagents/service/adapters/billingprovider/stripe"
	supabasebroadcastpublisher "naokiagents/service/adapters/broadcastpublisher/supabase"
	"naokiagents/service/adapters/emailsender/smtp"
	mcpoauthsigner "naokiagents/service/adapters/installstatesigner/hmac"
	mcphttp "naokiagents/service/adapters/mcpclient/streamablehttp"
	mcpoauthhttp "naokiagents/service/adapters/mcpoauth/httpclient"
	yamlparser "naokiagents/service/adapters/naokifileparser/yaml"
	objectstoresupabase "naokiagents/service/adapters/objectstore/supabase"
	acctrepo "naokiagents/service/adapters/repositories/accountrepository/postgresql"
	billingeventrepo "naokiagents/service/adapters/repositories/billingeventrepository/postgresql"
	billingoverriderepo "naokiagents/service/adapters/repositories/billingoverriderepository/postgresql"
	billingplanrepo "naokiagents/service/adapters/repositories/billingplanrepository/postgresql"
	billingsubrepo "naokiagents/service/adapters/repositories/billingsubscriptionrepository/postgresql"
	bucketrepo "naokiagents/service/adapters/repositories/bucketrepository/postgresql"
	environmentrepo "naokiagents/service/adapters/repositories/environmentrepository/postgresql"
	llmcredentialrepo "naokiagents/service/adapters/repositories/llmorgcredentialrepository/postgresql"
	llmorgmodelrepo "naokiagents/service/adapters/repositories/llmorgmodelrepository/postgresql"
	llmspendlimitrepo "naokiagents/service/adapters/repositories/llmspendlimitrepository/postgresql"
	llmusagerepo "naokiagents/service/adapters/repositories/llmusagerepository/postgresql"
	mcpserverrepo "naokiagents/service/adapters/repositories/mcpserverrepository/postgresql"
	memorymaintenancerepo "naokiagents/service/adapters/repositories/memorymaintenance/postgresql"
	naokifilevirtualsrepo "naokiagents/service/adapters/repositories/naokifilerepository/postgresql"
	objectrepo "naokiagents/service/adapters/repositories/objectrepository/postgresql"
	orgagentrepo "naokiagents/service/adapters/repositories/orgagentrepository/postgresql"
	orgrepo "naokiagents/service/adapters/repositories/organizationrepository/postgresql"
	orgrolerepo "naokiagents/service/adapters/repositories/orgrolerepository/postgresql"
	orgruntimesettingsrepo "naokiagents/service/adapters/repositories/orgruntimesettingsrepository/postgresql"
	orgsubstatusrepo "naokiagents/service/adapters/repositories/orgsubstatusrepository/postgresql"
	prjrolerepo "naokiagents/service/adapters/repositories/prjrolerepository/postgresql"
	projectrepo "naokiagents/service/adapters/repositories/projectrepository/postgresql"
	repoimgrepo "naokiagents/service/adapters/repositories/repoimagebuildrepository/postgresql"
	sessionstaterepo "naokiagents/service/adapters/repositories/sessionstaterepository/postgresql"
	slackrepo "naokiagents/service/adapters/repositories/slackintegrationrepository/postgresql"
	supabaseintegrationsrepo "naokiagents/service/adapters/repositories/supabaseintegrations/postgresql"
	templaterepo "naokiagents/service/adapters/repositories/templaterepository/postgresql"
	threadrepo "naokiagents/service/adapters/repositories/threadrepository/postgresql"
	ticketrepo "naokiagents/service/adapters/repositories/ticketrepository/postgresql"
	installrepo "naokiagents/service/adapters/repositories/vcsinstallationrepository/postgresql"
	linkrepo "naokiagents/service/adapters/repositories/vcsrepositorylinkrepository/postgresql"
	reporepo "naokiagents/service/adapters/repositories/vcsrepositoryrepository/postgresql"
	identityrepo "naokiagents/service/adapters/repositories/vcsuseridentityrepository/postgresql"
	supabasemanagement "naokiagents/service/adapters/supabasemanagement/httpclient"
	pgtx "naokiagents/service/adapters/txmanager/postgresql"
	ghvcs "naokiagents/service/adapters/vcsprovider/github"
	webfetch "naokiagents/service/adapters/webfetch/readability"
	websearch "naokiagents/service/adapters/websearch/tavily"
	llmusagereaper "naokiagents/service/adapters/workers/llmusagereaper"
	memorypromoter "naokiagents/service/adapters/workers/memorypromoter"
	memoryreaper "naokiagents/service/adapters/workers/memoryreaper"
	storagereaper "naokiagents/service/adapters/workers/storagereaper"
	"naokiagents/service/core/application/interfaces"
	authprovision "naokiagents/service/core/application/services/authprovision"
	entitlementssvc "naokiagents/service/core/application/services/billing/entitlements"
	subscriptionssvc "naokiagents/service/core/application/services/billing/subscriptions"
	broadcastsvc "naokiagents/service/core/application/services/broadcast"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	supabaseintegrationssvc "naokiagents/service/core/application/services/integrations/supabase"
	jobdispatchsvc "naokiagents/service/core/application/services/jobdispatch"
	organizationmembership "naokiagents/service/core/application/services/organizationmembership"
	organizationprovision "naokiagents/service/core/application/services/organizationprovision"
	objectstorage "naokiagents/service/core/application/services/storage/objectstorage"
	checkoutwebhook "naokiagents/service/core/application/usecases/billing/capabilities/webhooks/checkout"
	subscriptionwebhook "naokiagents/service/core/application/usecases/billing/capabilities/webhooks/subscription"
	listplans "naokiagents/service/core/application/usecases/billing/resources/plans/list"
	signin "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signin"
	signup "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signup"
	sendotp "naokiagents/service/core/application/usecases/identity/capabilities/otp/send"
	verifyotp "naokiagents/service/core/application/usecases/identity/capabilities/otp/verify"
	getavatar "naokiagents/service/core/application/usecases/identity/resources/avatars/get"
	removeavatar "naokiagents/service/core/application/usecases/identity/resources/avatars/remove"
	setavatar "naokiagents/service/core/application/usecases/identity/resources/avatars/set"
	completesupabase "naokiagents/service/core/application/usecases/organizations/capabilities/supabaseconnections/complete"
	startsupabase "naokiagents/service/core/application/usecases/organizations/capabilities/supabaseconnections/start"
	createllmcredential "naokiagents/service/core/application/usecases/organizations/resources/llmcredentials/create"
	deletellmcredential "naokiagents/service/core/application/usecases/organizations/resources/llmcredentials/delete"
	listllmcredentials "naokiagents/service/core/application/usecases/organizations/resources/llmcredentials/list"
	verifyllmcredential "naokiagents/service/core/application/usecases/organizations/resources/llmcredentials/verify"
	listllmmodels "naokiagents/service/core/application/usecases/organizations/resources/llmmodels/list"
	resetllmmodels "naokiagents/service/core/application/usecases/organizations/resources/llmmodels/reset"
	updatellmmodels "naokiagents/service/core/application/usecases/organizations/resources/llmmodels/update"
	getllmspendlimits "naokiagents/service/core/application/usecases/organizations/resources/llmspendlimits/get"
	updatellmspendlimits "naokiagents/service/core/application/usecases/organizations/resources/llmspendlimits/update"
	createorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/create"
	listorganizations "naokiagents/service/core/application/usecases/organizations/resources/organizations/list"
	listorganizationroles "naokiagents/service/core/application/usecases/organizations/resources/roles/list"
	getruntimesettings "naokiagents/service/core/application/usecases/organizations/resources/runtimesettings/get"
	updateruntimesettings "naokiagents/service/core/application/usecases/organizations/resources/runtimesettings/update"
	disconnectsupabase "naokiagents/service/core/application/usecases/organizations/resources/supabaseconnections/disconnect"
	listsupabaseconnections "naokiagents/service/core/application/usecases/organizations/resources/supabaseconnections/list"
	discoversupabase "naokiagents/service/core/application/usecases/projects/capabilities/supabaseprojects/discover"
	linkintegration "naokiagents/service/core/application/usecases/projects/resources/integrationresources/link"
	listintegrations "naokiagents/service/core/application/usecases/projects/resources/integrationresources/list"
	listintegrationrefs "naokiagents/service/core/application/usecases/projects/resources/integrationresources/listreferences"
	renameintegration "naokiagents/service/core/application/usecases/projects/resources/integrationresources/rename"
	unlinkintegration "naokiagents/service/core/application/usecases/projects/resources/integrationresources/unlink"
	listprojectroles "naokiagents/service/core/application/usecases/projects/resources/roles/list"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
	"naokiagents/service/presentation/service/internal/bootstrap/composition"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/database"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
	"naokiagents/service/presentation/service/internal/bootstrap/llmregistry"
	"naokiagents/service/presentation/service/internal/bootstrap/logging"
	conversationspg "naokiagents/services/conversations/postgres"
)

func WireInfra(cfg config.Config, d *dependencies.Dependencies) (*state, error) {
	if cfg.Application.PublishableKey == "" {
		return nil, fmt.Errorf("EXTERNALS__SUPABASE__PUBLISHABLE_KEY is required")
	}

	// ── Database ─────────────────────────────────────────────────
	db := d.DB
	if db == nil {
		var err error
		db, err = database.Open(cfg.Application.DatabaseURL)
		if err != nil {
			return nil, fmt.Errorf("open database: %w", err)
		}
		d.DB = db
	}
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("ping database: %w", err)
	}

	if cfg.Sessions.Enabled {
		leaseTimeout := time.Duration(cfg.Sessions.MaxMinutesLease) * time.Minute
		if n, err := sessionstaterepo.ClearExpiredSendLeases(context.Background(), db, leaseTimeout); err != nil {
			fmt.Fprintf(os.Stderr, "clear expired session send leases on boot: %v\n", err)
		} else if n > 0 {
			fmt.Printf("cleared %d expired interactive-session send lease(s) on boot\n", n)
		}
	}
	logger := logging.BuildLogger(cfg, db)
	d.Infra.Logger = logger
	if d.Infra.LLMRegistry == nil {
		d.Infra.LLMRegistry = llmregistry.NewFromEnv(d.Infra.LLMPricing)
	}

	ecosystemSvc, err := buildEcosystem(cfg.Environments, cfg.Jobs.Eval.Image, cfg.Application.EnvironmentDomain)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	d.Infra.Ecosystem = ecosystemSvc

	// ── Auth provider ────────────────────────────────────────────
	auth, err := supabase.New(supabase.Config{BaseURL: cfg.Application.SupabaseURL, APIKey: cfg.Application.PublishableKey})
	if err != nil {
		return nil, fmt.Errorf("init auth provider: %w", err)
	}
	d.Infra.AuthProvider = auth

	// ── Broadcast publisher (Supabase Realtime) ───────────────────
	// Best-effort: if the secret key is absent BroadcastPublisher stays nil.
	if cfg.Application.PublishableKey != "" && cfg.Application.SecretKey != "" {
		pub, err := supabasebroadcastpublisher.New(supabasebroadcastpublisher.Config{
			SupabaseURL:    cfg.Application.SupabaseURL,
			PublishableKey: cfg.Application.PublishableKey,
			SecretKey:      cfg.Application.SecretKey,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "broadcast publisher init failed; realtime broadcast disabled: %v\n", err)
		} else {
			d.Infra.BroadcastPublisher = pub
		}
	}
	pg := postgresql.New(db)
	conversationsService := conversationspg.New(db)
	d.Infra.Conversations = conversationsService
	d.Infra.LLMUsageReaper = llmusagereaper.NewReaper(llmusagerepo.NewRepository(pg), llmusagereaper.Config{}, logger)
	memoryMaintenance := memorymaintenancerepo.NewRepository(pg)
	d.Infra.MemoryReaper = memoryreaper.NewReaper(memoryMaintenance, memoryreaper.Config{}, logger)
	d.Infra.MemoryPromotion = memoryMaintenance
	if d.Infra.LLMRegistry != nil {
		// Proposals are recipes for the NAOKIFILE agent, so they use its model.
		d.Infra.MemoryPromoter = memorypromoter.NewPromoter(memoryMaintenance, d.Infra.LLMRegistry.StrictRoutingClient(),
			memorypromoter.Config{Model: cfg.Jobs.ModelFor(job.KindNaokifileEvaluation)}, logger)
	}
	d.Infra.EnvironmentRoutingReader = environmentrepo.NewRoutingReader(pg)
	txMgr := pgtx.NewTxManager(pg)

	// ── Platform-scoped repositories ─────────────────────────────
	r := &d.Repos
	r.Account = acctrepo.NewRepository(pg)
	r.Organization = orgrepo.NewRepository(pg)
	r.OrgRole = orgrolerepo.NewRepository(pg)
	r.ProjectRole = prjrolerepo.NewRepository(pg)
	r.OrgSubStatus = orgsubstatusrepo.NewRepository(pg)
	d.Services.Broadcast = broadcastsvc.New(d.Infra.BroadcastPublisher)
	r.VCSInstallation = installrepo.NewRepository(pg)
	r.VCSLinkLookup = linkrepo.NewPlatformLookup(pg)
	identities := identityrepo.NewRepository(pg, cfg.Secrets.ProjectKey)
	r.VCSUserIdentity = identities
	if cfg.Secrets.ProjectKey != "" {
		if n, err := identities.EncryptPlaintextTokens(context.Background()); err != nil {
			fmt.Fprintf(os.Stderr, "encrypt plaintext vcs tokens on boot: %v\n", err)
		} else if n > 0 {
			fmt.Printf("encrypted %d plaintext vcs access token(s) on boot\n", n)
		}
	}
	r.VCSRepository = reporepo.NewRepository(pg)
	r.RepoImageBuild = repoimgrepo.NewRepository(pg)
	r.Naokifile = naokifilevirtualsrepo.NewRepository(pg)
	r.Template = templaterepo.NewRepository(pg)
	r.LLMOrgCredential = llmcredentialrepo.NewRepository(pg)
	r.LLMOrgModel = llmorgmodelrepo.NewRepository(pg)
	r.OrgRuntimeSettings = orgruntimesettingsrepo.NewRepository(pg)
	r.LLMSpendLimit = llmspendlimitrepo.NewRepository(pg)
	r.SlackIntegration = slackrepo.NewRepository(pg)
	r.BillingPlan = billingplanrepo.NewRepository(pg)
	r.BillingSubscription = billingsubrepo.NewRepository(pg)
	r.BillingOverride = billingoverriderepo.NewRepository(pg)
	r.BillingEvent = billingeventrepo.NewRepository(pg)
	r.Thread = threadrepo.NewRepository(pg)
	if cfg.SupabaseIntegrations.Enabled {
		if cfg.Secrets.ProjectKey == "" || cfg.Secrets.ProjectKeyID == "" {
			return nil, fmt.Errorf("Supabase integrations require INTERNAL__SECRETS__PROJECT__KEY and KEY_ID")
		}
		management, err := supabasemanagement.New(supabasemanagement.Config{
			BaseURL: cfg.SupabaseIntegrations.BaseURL, ClientID: cfg.SupabaseIntegrations.ClientID,
			ClientSecret: cfg.SupabaseIntegrations.ClientSecret, RedirectURI: cfg.SupabaseIntegrations.RedirectURL,
		})
		if err != nil {
			return nil, fmt.Errorf("init Supabase Management API: %w", err)
		}
		repository := supabaseintegrationsrepo.New(pg)
		service, err := supabaseintegrationssvc.NewService(repository, management, cfg.Secrets.ProjectKey, cfg.Secrets.ProjectKeyID)
		if err != nil {
			return nil, err
		}
		r.SupabaseIntegration = repository
		d.Services.SupabaseIntegration = service
		d.UseCases.StartSupabaseOAuth = startsupabase.NewUseCase(repository, management, cfg.Secrets.ProjectKey, cfg.Secrets.ProjectKeyID)
		d.UseCases.CompleteSupabaseOAuth = completesupabase.NewUseCase(repository, management, cfg.SupabaseIntegrations.RedirectURL, cfg.Secrets.ProjectKey, cfg.Secrets.ProjectKeyID)
		d.UseCases.ListSupabaseConnections = listsupabaseconnections.NewUseCase(repository)
		d.UseCases.DisconnectSupabase = disconnectsupabase.NewUseCase(repository)
		d.UseCases.DiscoverSupabaseProjects = discoversupabase.NewUseCase(service)
		d.UseCases.LinkSupabaseProject = linkintegration.NewUseCase(repository, service)
		d.UseCases.ListProjectIntegrations = listintegrations.NewUseCase(repository)
		d.UseCases.ListIntegrationReferences = listintegrationrefs.NewUseCase(repository, repository)
		d.UseCases.RenameIntegrationResource = renameintegration.NewUseCase(repository, cfg.Secrets.ProjectKey)
		d.UseCases.UnlinkSupabaseProject = unlinkintegration.NewUseCase(repository)
	}

	// ── Object storage (stg_ metadata + Supabase Storage bytes) ──
	bucketRepo := bucketrepo.NewRepository(pg)
	objectRepo := objectrepo.NewRepository(pg)
	// Concrete repos that also satisfy the narrow object-pointer ports.
	accountAvatarPtr := acctrepo.NewRepository(pg)
	r.AccountAvatar = accountAvatarPtr
	orgLogoPtr := orgrepo.NewRepository(pg)

	var objectStore output.ObjectStore
	if cfg.Application.SecretKey != "" {
		store, err := objectstoresupabase.New(objectstoresupabase.Config{
			SupabaseURL: cfg.Application.SupabaseURL,
			SecretKey:   cfg.Application.SecretKey,
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "object store init failed; image storage disabled: %v\n", err)
		} else {
			objectStore = store
		}
	}
	var objectStorageSvc interfaces.ObjectStorageService
	if objectStore != nil {
		objectStorageSvc = objectstorage.NewService(objectStore, objectRepo, bucketRepo, 0)
		d.UseCases.SetAvatar = setavatar.NewUseCase(objectStorageSvc, bucketRepo, accountAvatarPtr)
		d.UseCases.GetAvatar = getavatar.NewUseCase(objectStorageSvc, accountAvatarPtr)
		d.UseCases.RemoveAvatar = removeavatar.NewUseCase(objectStorageSvc, accountAvatarPtr)
		// Idempotent background reaper for orphaned objects (plan §5).
		d.Infra.StorageReaper = storagereaper.NewReaper(objectRepo, bucketRepo, objectStore, storagereaper.Config{}, logger)
	}
	d.Services.ObjectStorage = objectStorageSvc

	parser := yamlparser.New()
	imgBuilder, err := buildImageBuilder(context.Background(), cfg.Environments)
	if err != nil {
		return nil, err
	}

	jobQueueAll, err := buildJobQueue(cfg.Jobs.Driver, pg)
	if err != nil {
		return nil, err
	}
	countOrg := currentorganization.New("")
	envUsage := environmentrepo.NewUsageRepository(pg)
	globalEntitlements := entitlementssvc.NewService(
		cfg.Billing.Enabled,
		cfg.Billing.DefaultPlanCode,
		r.BillingPlan,
		r.BillingSubscription,
		r.BillingOverride,
		r.Organization,
		projectrepo.NewRepository(pg, countOrg),
		linkrepo.NewRepository(pg, countOrg),
		ticketrepo.NewRepository(pg, countOrg, conversationsService),
		r.Thread,
		mcpserverrepo.NewRepository(pg, countOrg, cfg.Secrets.ProjectKey),
		r.LLMOrgCredential,
		envUsage,
	)
	d.Services.JobDispatch = jobdispatchsvc.New(jobQueueAll, globalEntitlements)
	var app *composition.App
	d.Infra.PreviewLimits = composition.NewPreviewLimits(
		cfg.Billing.Enabled,
		cfg.Environments.BootDisabled,
		globalEntitlements,
		envUsage,
		func() *composition.App { return app },
		logger,
	)

	var billingProvider output.BillingProvider = billingnoop.New()
	if cfg.Billing.Enabled {
		if cfg.Billing.StripeSecretKey == config.MockStripeSecretKey {
			billingProvider = billingmock.New()
		} else {
			billingProvider = stripebilling.New(cfg.Billing.StripeSecretKey)
		}
	}
	d.Infra.BillingProvider = billingProvider
	d.Services.Subscriptions = subscriptionssvc.NewService(
		cfg.Billing.Enabled,
		cfg.Billing.DefaultPlanCode,
		r.BillingPlan,
		r.BillingSubscription,
		r.Organization,
		billingProvider,
		d.Services.JobDispatch,
	)

	// ── VCS provider (app-level) ─────────────────────────────────
	var vcsAppClient output.VCSAppClient
	if cfg.GitHub.App.AppID != 0 && len(cfg.GitHub.App.PrivateKey) > 0 {
		reg, err := ghvcs.NewRegistry(ghvcs.Config{
			AppID:         cfg.GitHub.App.AppID,
			PrivateKeyPEM: cfg.GitHub.App.PrivateKey,
			WebhookSecret: cfg.GitHub.App.WebhookSecret,
		})
		if err != nil {
			return nil, fmt.Errorf("init GitHub VCS registry: %w", err)
		}
		d.Infra.VCSRegistry = reg
		vcsAppClient = reg
	}

	// A relay that names a user (Resend: "resend") also wants its password. Half
	// a credential would wire a sender that fails auth on every invite; stay
	// inert instead, as with no host at all, and say why on boot.
	var emailSender output.EmailSender
	switch {
	case cfg.SMTP.Host == "":
	case cfg.SMTP.User != "" && cfg.SMTP.Pass == "":
		fmt.Fprintf(os.Stderr, "SMTP user set without EXTERNALS__SMTP__PASSWORD; email sending disabled for host %s\n", cfg.SMTP.Host)
	default:
		emailSender = smtp.NewSender(smtp.Config{
			Host: cfg.SMTP.Host, Port: cfg.SMTP.Port,
			User: cfg.SMTP.User, Pass: cfg.SMTP.Pass,
		})
	}

	// ── Agent-loop web providers (ports; tool dispatch lives in core) ──
	d.Infra.WebFetch = webfetch.New()
	if key := strings.TrimSpace(cfg.Web.TavilyAPIKey); key != "" {
		p, err := websearch.New(key)
		if err != nil {
			fmt.Fprintf(os.Stderr, "web search provider init failed; web_search disabled: %v\n", err)
		} else {
			d.Infra.WebSearch = p
		}
	}

	// ── MCP provider (kill-switch EXTERNALS:MCP:ENABLED). Nil when disabled so
	// the meta-tools are not injected into any loop. ──
	var mcpProvider output.MCPProvider
	var mcpOAuthClient output.MCPOAuthClient
	var mcpOAuthSigner output.MCPOAuthStateSigner
	if cfg.MCP.Enabled {
		mcpProvider = mcphttp.New(cfg.MCP.AllowPrivate)
		// OAuth is opt-in: it needs a signing secret. Without it, static /
		// header servers still work; OAuth servers stay needs_authorization.
		if secret := cfg.MCP.OAuthStateSecret; secret != "" {
			signer, err := mcpoauthsigner.NewMCPOAuth([]byte(secret))
			if err != nil {
				return nil, fmt.Errorf("mcp oauth signer: %w", err)
			}
			mcpOAuthSigner = signer
			var static []mcpoauthhttp.StaticClient
			if id := strings.TrimSpace(cfg.MCP.GoogleOAuthClientID); id != "" {
				static = append(static, mcpoauthhttp.StaticClient{
					IssuerHost:   "accounts.google.com",
					ClientID:     id,
					ClientSecret: strings.TrimSpace(cfg.MCP.GoogleOAuthClientSecret),
				})
			}
			mcpOAuthClient = mcpoauthhttp.New(cfg.MCP.AllowPrivate, static...)
		}
	}
	d.Infra.MCP = mcpProvider

	orgKeys, err := newOrgKeys(cfg.Secrets, pg)
	if err != nil {
		return nil, err
	}
	d.Infra.OrgKeys = orgKeys
	if d.Infra.LLMRegistry != nil {
		d.Infra.LLMRegistry.WithBYOK(r.LLMOrgCredential, orgKeys)
	}
	d.UseCases.CreateLLMCredential = createllmcredential.NewUseCase(r.LLMOrgCredential, orgKeys, globalEntitlements)
	d.UseCases.ListLLMCredentials = listllmcredentials.NewUseCase(r.LLMOrgCredential, orgKeys)
	d.UseCases.DeleteLLMCredential = deletellmcredential.NewUseCase(r.LLMOrgCredential, orgKeys)
	d.UseCases.VerifyLLMCredential = verifyllmcredential.NewUseCase(r.LLMOrgCredential, orgKeys, d.Infra.LLMRegistry)
	d.UseCases.ListLLMModels = listllmmodels.NewUseCase(r.LLMOrgModel, d.Infra.LLMModels, r.LLMOrgCredential, d.Infra.LLMRegistry)
	d.UseCases.UpdateLLMModels = updatellmmodels.NewUseCase(r.LLMOrgModel, d.Infra.LLMModels, r.LLMOrgCredential, d.Infra.LLMRegistry)
	d.UseCases.ResetLLMModels = resetllmmodels.NewUseCase(r.LLMOrgModel, d.Infra.LLMModels, r.LLMOrgCredential, d.Infra.LLMRegistry)
	d.UseCases.GetRuntimeSettings = getruntimesettings.NewUseCase(r.OrgRuntimeSettings)
	d.UseCases.UpdateRuntimeSettings = updateruntimesettings.NewUseCase(r.OrgRuntimeSettings)
	d.UseCases.GetLLMSpendLimits = getllmspendlimits.NewUseCase(r.LLMSpendLimit, llmusagerepo.NewRepository(pg))
	d.UseCases.UpdateLLMSpendLimits = updatellmspendlimits.NewUseCase(r.LLMSpendLimit)

	app = composition.NewApp()
	if err := composition.RegisterAll(app, composition.RegisterDeps{
		PG:            pg,
		Conversations: conversationsService,
		TxMgr:         txMgr,
		Logger:        logger,
		Broadcast:     d.Services.Broadcast,
		JobDispatch:   d.Services.JobDispatch,
		Platform: composition.PlatformRepos{
			Account:             r.Account,
			Organization:        r.Organization,
			OrgRole:             r.OrgRole,
			ProjectRole:         r.ProjectRole,
			OrgSubStatus:        r.OrgSubStatus,
			Naokifile:           r.Naokifile,
			VCSInstallation:     r.VCSInstallation,
			VCSRepository:       r.VCSRepository,
			RepoImageBuild:      r.RepoImageBuild,
			Template:            r.Template,
			JobQueue:            jobQueueAll,
			BillingPlan:         r.BillingPlan,
			BillingSubscription: r.BillingSubscription,
			BillingOverride:     r.BillingOverride,
			BillingEvent:        r.BillingEvent,
			LLMOrgCredential:    r.LLMOrgCredential,
			LLMOrgModel:         r.LLMOrgModel,
			OrgRuntimeSettings:  r.OrgRuntimeSettings,
			LLMSpendLimit:       r.LLMSpendLimit,
			EnvironmentUsage:    envUsage,
			Thread:              r.Thread,
		},
		ObjectStorage:                  objectStorageSvc,
		BucketRepo:                     bucketRepo,
		OrgLogoPointer:                 orgLogoPtr,
		AccountAvatarPointer:           accountAvatarPtr,
		LLMRegistry:                    d.Infra.LLMRegistry,
		PricingCatalog:                 d.Infra.LLMPricing,
		Parser:                         parser,
		ImageBuilder:                   imgBuilder,
		JobsEnabled:                    cfg.Jobs.Enabled,
		JobsAgentic:                    cfg.Jobs.Agentic,
		ProjectSecretKey:               cfg.Secrets.ProjectKey,
		ProjectSecretKeyID:             cfg.Secrets.ProjectKeyID,
		OrgKeys:                        orgKeys,
		InviteEmailDispatch:            emailSender != nil,
		OrganizationInvitationCallback: cfg.Application.OrganizationInvitationCallback,
		SMTPOutboundFrom:               cfg.SMTP.OutboundNotifyFrom,
		VCSRegistry:                    d.Infra.VCSRegistry,
		WebSearch:                      d.Infra.WebSearch,
		WebFetch:                       d.Infra.WebFetch,
		MCPProvider:                    mcpProvider,
		MCPEnabled:                     cfg.MCP.Enabled,
		MCPOAuthClient:                 mcpOAuthClient,
		MCPOAuthSigner:                 mcpOAuthSigner,
		MCPOAuthRedirectURI:            strings.TrimRight(cfg.Application.BaseURL, "/") + "/v1/mcp/oauth/callback",
		Ecosystem:                      d.Infra.Ecosystem,
		EnvironmentDomain:              cfg.Application.EnvironmentDomain,
		EnvironmentPublicBaseURL:       cfg.Application.BaseURL,
		EnvironmentTTL:                 cfg.Application.EnvironmentTTL,
		SupabaseIntegrationRepository:  r.SupabaseIntegration,
		SupabaseIntegrationService:     d.Services.SupabaseIntegration,
		Chat: composition.ChatConfig{
			Enabled:            cfg.Chat.Enabled,
			MaxIterations:      cfg.Chat.MaxIterations,
			MaxMinutesTimeout:  cfg.Chat.MaxMinutesTimeout,
			MaxMinutesLease:    cfg.Chat.MaxMinutesLease,
			DefaultModel:       cfg.Chat.DefaultModel,
			MaxHistoryMessages: cfg.Chat.MaxHistoryMessages,
			MaxHistoryTokens:   cfg.Chat.MaxHistoryTokens,
		},
		Sessions: composition.SessionsConfig{
			Enabled:                 cfg.Sessions.Enabled,
			MaxIterations:           cfg.Sessions.MaxIterations,
			MaxMinutesTimeout:       cfg.Sessions.MaxMinutesTimeout,
			MaxMinutesLease:         cfg.Sessions.MaxMinutesLease,
			DefaultModel:            cfg.Sessions.DefaultModel,
			MaxHistoryMessages:      cfg.Sessions.MaxHistoryMessages,
			MaxHistoryTokens:        cfg.Sessions.MaxHistoryTokens,
			EnvTTLHours:             cfg.Sessions.EnvTTLHours,
			PersistAgentModel:       cfg.Sessions.PersistAgentModel,
			PersistAgentTimeoutMins: cfg.Sessions.PersistAgentTimeoutMins,
			// One cheap call per turn: the override, else the model background
			// work already runs on (the memory promoter's), else the turn's.
			StateModel: firstNonEmpty(cfg.Sessions.StateModel, cfg.Jobs.ModelFor(job.KindNaokifileEvaluation)),
		},
		Agentic: composition.AgenticConfig{
			Enabled:            cfg.Agentic.Enabled,
			MaxIterations:      cfg.Agentic.MaxIterations,
			MaxMinutesTimeout:  cfg.Agentic.MaxMinutesTimeout,
			MaxMinutesLease:    cfg.Agentic.MaxMinutesLease,
			DefaultModel:       cfg.Agentic.DefaultModel,
			MaxHistoryMessages: cfg.Agentic.MaxHistoryMessages,
			MaxHistoryTokens:   cfg.Agentic.MaxHistoryTokens,
		},
		BillingEnabled:         cfg.Billing.Enabled,
		PreviewLimits:          d.Infra.PreviewLimits,
		BillingDefaultPlanCode: cfg.Billing.DefaultPlanCode,
		Subscriptions:          d.Services.Subscriptions,
		BillingProvider:        billingProvider,
		CheckoutSuccessURL:     cfg.Billing.CheckoutSuccessURL,
		CheckoutCancelURL:      cfg.Billing.CheckoutCancelURL,
		PortalReturnURL:        cfg.Billing.PortalReturnURL,
	}); err != nil {
		return nil, err
	}
	d.App = app

	// EnvironmentProxy needs the built container — deferred to WireWorkers after all
	// AddScoped/AddSingleton registrations complete.

	// ── Identity ─────────────────────────────────────────────────
	d.Services.OrganizationMembership = organizationmembership.NewService(r.Organization)
	d.Services.OrganizationProvision = organizationprovision.NewService(
		d.Services.OrganizationMembership,
		func(orgID string) output.OrgAgentRepository {
			return orgagentrepo.NewRepository(pg, currentorganization.New(orgID))
		},
		bucketRepo,
		d.Services.Subscriptions,
	)
	d.Services.AuthProvision = authprovision.NewService(txMgr, r.Account, r.Organization, d.Services.OrganizationProvision)
	d.UseCases.Signup = signup.NewUseCase(auth, d.Services.AuthProvision)
	d.UseCases.Signin = signin.NewUseCase(auth, d.Services.AuthProvision)
	d.UseCases.SendOTP = sendotp.NewUseCase(auth)
	d.UseCases.VerifyOTP = verifyotp.NewUseCase(auth, d.Services.AuthProvision)
	d.UseCases.ListMyOrganizations = listorganizations.NewUseCase(r.Organization)

	// ── Organization use cases (global) ──────────────────────────
	d.UseCases.CreateOrganization = createorganization.NewUseCase(
		r.Organization, txMgr, d.Services.OrganizationProvision,
	)
	d.UseCases.ListOrgRoles = listorganizationroles.NewUseCase(r.OrgRole)
	d.UseCases.ListProjectRoles = listprojectroles.NewUseCase(r.ProjectRole)
	d.UseCases.ListBillingPlans = listplans.NewUseCase(r.BillingPlan)
	d.UseCases.CheckoutWebhook = checkoutwebhook.NewUseCase(txMgr, r.BillingEvent, d.Services.Subscriptions)
	d.UseCases.SubscriptionWebhook = subscriptionwebhook.NewUseCase(txMgr, r.BillingEvent, d.Services.Subscriptions)

	return &state{
		logger:       logger,
		txMgr:        txMgr,
		jobQueueAll:  jobQueueAll,
		parser:       parser,
		imgBuilder:   imgBuilder,
		emailSender:  emailSender,
		vcsAppClient: vcsAppClient,
		pg:           pg,
	}, nil
}

// firstNonEmpty is the first value that is not blank, trimmed.
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v = strings.TrimSpace(v); v != "" {
			return v
		}
	}
	return ""
}
