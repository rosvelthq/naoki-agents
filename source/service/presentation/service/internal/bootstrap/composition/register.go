package composition

import (
	"fmt"
	"time"

	yamlparser "naokiagents/service/adapters/naokifileparser/yaml"
	"naokiagents/service/adapters/permissionenforcer"
	actionrunrepo "naokiagents/service/adapters/repositories/actionrunrepository/postgresql"
	chatrepo "naokiagents/service/adapters/repositories/chatrepository/postgresql"
	inviterepo "naokiagents/service/adapters/repositories/invitetokenrepository/postgresql"
	llmspendlimitrepo "naokiagents/service/adapters/repositories/llmspendlimitrepository/postgresql"
	llmusagerepo "naokiagents/service/adapters/repositories/llmusagerepository/postgresql"
	mcpconnectionstore "naokiagents/service/adapters/repositories/mcpconnectionstore/postgresql"
	mcpserverrepo "naokiagents/service/adapters/repositories/mcpserverrepository/postgresql"
	orgagentrepo "naokiagents/service/adapters/repositories/orgagentrepository/postgresql"
	orgdirectiverepo "naokiagents/service/adapters/repositories/orgdirectiverepository/postgresql"
	orgskillrepo "naokiagents/service/adapters/repositories/orgskillrepository/postgresql"
	projectmemberrepo "naokiagents/service/adapters/repositories/projectmemberrepository/postgresql"
	projectrepo "naokiagents/service/adapters/repositories/projectrepository/postgresql"
	projectvarsrepo "naokiagents/service/adapters/repositories/projectvariables/postgresql"
	sessionstaterepo "naokiagents/service/adapters/repositories/sessionstaterepository/postgresql"
	ticketagentrepo "naokiagents/service/adapters/repositories/ticketagentrepository/postgresql"
	tkteventrepo "naokiagents/service/adapters/repositories/ticketeventrepository/postgresql"
	ticketmemberrepo "naokiagents/service/adapters/repositories/ticketmemberrepository/postgresql"
	ticketrepo "naokiagents/service/adapters/repositories/ticketrepository/postgresql"
	trackerrepo "naokiagents/service/adapters/repositories/tickettrackerrepository/postgresql"
	ticketoverlaysrepo "naokiagents/service/adapters/repositories/ticketvariableoverlays/postgresql"
	linkrepo "naokiagents/service/adapters/repositories/vcsrepositorylinkrepository/postgresql"
	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	assistantreads "naokiagents/service/core/application/services/chat/assistantreads"
	assistantstatus "naokiagents/service/core/application/services/chat/assistantstatus"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/application/services/dependencyanalyzer"
	"naokiagents/service/core/application/services/llmcapabilities"
	"naokiagents/service/core/application/services/llmmodels/modelpolicy"
	llmspendlimits "naokiagents/service/core/application/services/llmspendlimits"
	mcpserverssvc "naokiagents/service/core/application/services/mcp/servers"
	"naokiagents/service/core/application/services/messageattachments"
	organizationinvitesvc "naokiagents/service/core/application/services/organizationinvite"
	declaredreqs "naokiagents/service/core/application/services/projects"
	"naokiagents/service/core/application/services/promptresolver"
	objectstorage "naokiagents/service/core/application/services/storage/objectstorage"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	ticketeventappendsvc "naokiagents/service/core/application/services/tickets/ticketeventappend"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
	"naokiagents/service/infrastructure/postgresql"
	"naokiagents/service/presentation/service/internal/bootstrap/llmregistry"
	"naokiagents/services/conversations"
	"naokiagents/services/ecosystem"
)

// PlatformRepos holds platform-scoped singleton repositories shared across org scopes.
type PlatformRepos struct {
	Account             output.AccountRepository
	Organization        output.OrganizationRepository
	OrgRole             output.OrgRoleRepository
	ProjectRole         output.ProjectRoleRepository
	OrgSubStatus        output.OrgSubStatusRepository
	Naokifile           output.NaokifileRepository
	VCSInstallation     output.VCSInstallationRepository
	VCSRepository       output.VCSRepositoryRepository
	RepoImageBuild      output.RepoImageBuildRepository
	Template            output.TemplateRepository
	JobQueue            output.JobQueue
	BillingPlan         output.BillingPlanRepository
	BillingSubscription output.BillingSubscriptionRepository
	BillingOverride     output.BillingEntitlementOverrideRepository
	BillingEvent        output.BillingWebhookEventRepository
	LLMOrgCredential    output.LLMOrgCredentialRepository
	LLMOrgModel         output.LLMOrgModelRepository
	OrgRuntimeSettings  output.OrgRuntimeSettingsRepository
	LLMSpendLimit       output.LLMSpendLimitRepository
	EnvironmentUsage    output.EnvironmentUsageRepository
	Thread              output.ThreadRepository
}

type ticketMoveBundle struct {
	Move     ticketmove.TicketMoveService
	Analyzer dependencyanalyzer.Service
}

// ChatConfig holds chat feature settings for scoped registration.
type ChatConfig struct {
	Enabled            bool
	MaxIterations      int
	MaxMinutesTimeout  int
	MaxMinutesLease    int
	DefaultModel       string
	MaxHistoryMessages int
	MaxHistoryTokens   int
}

// SessionsConfig holds interactive session feature settings.
type SessionsConfig struct {
	Enabled            bool
	MaxIterations      int
	MaxMinutesTimeout  int
	MaxMinutesLease    int
	DefaultModel       string
	MaxHistoryMessages int
	MaxHistoryTokens   int
	EnvTTLHours        int

	PersistAgentModel       string
	PersistAgentTimeoutMins int

	// StateModel is the state keeper's model; empty → the turn's model.
	StateModel string
}

// AgenticConfig holds agentic chat (mention-triggered turns) feature settings.
type AgenticConfig struct {
	Enabled            bool
	MaxIterations      int
	MaxMinutesTimeout  int
	MaxMinutesLease    int
	DefaultModel       string
	MaxHistoryMessages int
	MaxHistoryTokens   int
}

// RegisterDeps holds bootstrap dependencies needed to register the org-scoped graph.
type RegisterDeps struct {
	ImageBuilder  output.ImageBuilder
	PG            *postgresql.Client
	Conversations conversations.Conversations
	TxMgr         output.TxManager
	Logger        output.Logger
	Broadcast     interfaces.BroadcastService
	JobDispatch   interfaces.JobDispatchService

	Platform PlatformRepos

	// Object storage (nil ObjectStorage disables the org-scoped image use cases).
	// The pointer accessors are plain DB reads with no storage dependency, so
	// they are always supplied and let list/detail reads embed signed URLs (D-27)
	// only when ObjectStorage is present.
	ObjectStorage        interfaces.ObjectStorageService
	BucketRepo           output.BucketRepository
	OrgLogoPointer       output.OrganizationLogoPointer
	AccountAvatarPointer output.AccountAvatarPointer

	LLMRegistry    *llmregistry.Registry
	PricingCatalog output.LLMPricingCatalog
	Parser         yamlparser.Parser

	JobsEnabled bool
	JobsAgentic bool

	ProjectSecretKey   string
	ProjectSecretKeyID string

	// OrgKeys seals secrets with each organization's own data key; nil when
	// neither KMS nor a local master key is configured.
	OrgKeys interfaces.OrgKeysService

	Chat     ChatConfig
	Sessions SessionsConfig
	Agentic  AgenticConfig

	InviteEmailDispatch            bool
	OrganizationInvitationCallback string
	SMTPOutboundFrom               string

	VCSRegistry output.VCSProviderRegistry
	WebSearch   output.WebSearchProvider
	WebFetch    output.WebFetchProvider

	// MCPProvider is nil when the MCP kill-switch is off; MCPEnabled gates
	// injection of the meta-tools into the ticket agent loops.
	MCPProvider output.MCPProvider
	MCPEnabled  bool

	// MCP OAuth (PR 3). Client/Signer are nil when no OAuth state secret is
	// configured; the CRUD/tool pipeline works without them.
	MCPOAuthClient      output.MCPOAuthClient
	MCPOAuthSigner      output.MCPOAuthStateSigner
	MCPOAuthRedirectURI string

	// Ecosystem is the configured driver through the Ecosystems service contract.
	// The legacy driver that used to sit beside it was retired here when the last
	// consumer moved: nothing this package registers names the legacy port now.
	Ecosystem                     ecosystem.Ecosystem
	EnvironmentDomain             string
	EnvironmentPublicBaseURL      string
	EnvironmentTTL                time.Duration
	SupabaseIntegrationRepository output.SupabaseIntegrationRepository
	SupabaseIntegrationService    interfaces.SupabaseIntegrationService

	BillingEnabled bool
	// PreviewLimits gates every preview boot (nil = no caps).
	PreviewLimits          interfaces.PreviewLimitsService
	BillingDefaultPlanCode string
	Subscriptions          interfaces.SubscriptionsService
	BillingProvider        output.BillingProvider
	CheckoutSuccessURL     string
	CheckoutCancelURL      string
	PortalReturnURL        string
}

// RegisterAll registers org-scoped repositories, services, and org-scoped use cases.
func RegisterAll(app *App, deps RegisterDeps) error {
	AddScoped(app, func(di.Resolver) (input.ScopeContext, error) {
		return currentorganization.NewScopeContext(), nil
	})
	AddScoped(app, func(r di.Resolver) (input.CurrentOrganization, error) {
		return currentorganization.FromScopeContext(di.MustGet[input.ScopeContext](r)), nil
	})

	org := func(r di.Resolver) input.CurrentOrganization {
		return di.MustGet[input.CurrentOrganization](r)
	}

	AddScoped(app, func(r di.Resolver) (output.OrgAgentRepository, error) {
		return orgagentrepo.NewRepository(deps.PG, org(r)), nil
	})
	AddScoped(app, func(r di.Resolver) (output.OrgSkillRepository, error) {
		return orgskillrepo.NewRepository(deps.PG, org(r)), nil
	})
	AddScoped(app, func(r di.Resolver) (output.OrgDirectiveRepository, error) {
		return orgdirectiverepo.NewRepository(deps.PG, org(r)), nil
	})
	AddScoped(app, func(r di.Resolver) (output.TicketAgentRepository, error) {
		return ticketagentrepo.NewRepository(deps.PG, org(r)), nil
	})
	AddScoped(app, func(r di.Resolver) (output.TicketMemberRepository, error) {
		return ticketmemberrepo.NewRepository(deps.PG, org(r)), nil
	})
	AddScoped(app, func(r di.Resolver) (output.ProjectMemberRepository, error) {
		return projectmemberrepo.NewRepository(deps.PG, org(r)), nil
	})
	AddScoped(app, func(r di.Resolver) (output.ProjectRepository, error) {
		return projectrepo.NewRepository(deps.PG, org(r)), nil
	})
	AddScoped(app, func(r di.Resolver) (output.TicketTrackerRepository, error) {
		return trackerrepo.NewRepository(deps.PG, org(r)), nil
	})
	AddScoped(app, func(r di.Resolver) (output.TicketRepository, error) {
		currentOrg, err := di.Get[input.CurrentOrganization](r)
		if err != nil {
			return nil, err
		}
		return ticketrepo.NewRepository(deps.PG, currentOrg, deps.Conversations), nil
	})
	AddScoped(app, func(r di.Resolver) (output.WorkStatusRepository, error) {
		currentOrg, err := di.Get[input.CurrentOrganization](r)
		if err != nil {
			return nil, err
		}
		return ticketrepo.NewWorkStatusRepository(deps.PG, currentOrg), nil
	})
	AddScoped(app, func(r di.Resolver) (output.AgenticThreadLeaseRepository, error) {
		currentOrg, err := di.Get[input.CurrentOrganization](r)
		if err != nil {
			return nil, err
		}
		return ticketrepo.NewRepository(deps.PG, currentOrg, deps.Conversations), nil
	})
	AddScoped(app, func(r di.Resolver) (output.CommentPinRepository, error) {
		currentOrg, err := di.Get[input.CurrentOrganization](r)
		if err != nil {
			return nil, err
		}
		return ticketrepo.NewRepository(deps.PG, currentOrg, deps.Conversations), nil
	})
	AddScoped(app, func(r di.Resolver) (output.TicketEventRepository, error) {
		return tkteventrepo.NewRepository(deps.PG, org(r)), nil
	})
	AddScoped(app, func(r di.Resolver) (output.ActionRunRepository, error) {
		return actionrunrepo.NewRepository(deps.PG, org(r)), nil
	})
	AddScoped(app, func(r di.Resolver) (output.ActionBindingRepository, error) {
		return actionrunrepo.NewRepository(deps.PG, org(r)), nil
	})
	AddScoped(app, func(r di.Resolver) (output.VariableRepository, error) {
		v, err := projectvarsrepo.New(deps.PG, org(r), deps.ProjectSecretKey, deps.ProjectSecretKeyID)
		if err != nil {
			panic(fmt.Sprintf("init project variables: %v", err))
		}
		return v, nil
	})
	if deps.SupabaseIntegrationRepository != nil {
		AddScoped(app, func(di.Resolver) (output.IntegrationResourceRepository, error) {
			return deps.SupabaseIntegrationRepository, nil
		})
	}
	AddScoped(app, func(r di.Resolver) (output.TicketVariableOverlayRepository, error) {
		o, err := ticketoverlaysrepo.New(deps.PG, org(r), deps.ProjectSecretKey, deps.ProjectSecretKeyID)
		if err != nil {
			panic(fmt.Sprintf("init ticket variable overlays: %v", err))
		}
		return o, nil
	})
	AddScoped(app, func(r di.Resolver) (output.MCPServerRepository, error) {
		// ProjectSecretKey is the pgcrypto key for the encrypted header
		// column (org-scoped, same mechanism as the OAuth tokens).
		return mcpserverrepo.NewRepository(deps.PG, org(r), deps.ProjectSecretKey), nil
	})
	AddScoped(app, func(r di.Resolver) (output.MCPConnectionStore, error) {
		// ProjectSecretKey doubles as the pgcrypto key for OAuth tokens
		// (same key as sensitive variables / MCP headers); empty → discovery-only.
		return mcpconnectionstore.NewStore(deps.PG, deps.ProjectSecretKey), nil
	})
	AddScoped(app, func(r di.Resolver) (interfaces.MCPServersService, error) {
		svc := mcpserverssvc.New(
			di.MustGet[output.MCPServerRepository](r),
			di.MustGet[output.MCPConnectionStore](r),
		)
		if deps.MCPOAuthClient != nil {
			svc = svc.WithOAuth(deps.MCPOAuthClient)
		}
		return svc, nil
	})
	AddScoped(app, func(r di.Resolver) (output.ChatRepository, error) {
		currentOrg, err := di.Get[input.CurrentOrganization](r)
		if err != nil {
			return nil, err
		}
		return chatrepo.NewRepository(currentOrg, deps.Conversations), nil
	})
	AddSingleton(app, func(r di.Resolver) (output.LLMUsageRepository, error) {
		return llmusagerepo.NewRepository(deps.PG), nil
	})
	AddSingleton(app, func(di.Resolver) (output.LLMSpendLimitRepository, error) {
		return llmspendlimitrepo.NewRepository(deps.PG), nil
	})
	AddSingleton(app, func(r di.Resolver) (interfaces.MonthlyLLMLimitService, error) {
		return llmspendlimits.New(di.MustGet[output.LLMSpendLimitRepository](r), di.MustGet[output.LLMUsageRepository](r)), nil
	})
	AddSingleton(app, func(r di.Resolver) (interfaces.MeteredCompleter, error) {
		return agentloopsvc.NewMeteredCompleter(
			di.MustGet[output.LLMUsageRepository](r), deps.PricingCatalog, deps.Logger,
		).WithMonthlyLimit(di.MustGet[interfaces.MonthlyLLMLimitService](r)), nil
	})
	AddSingleton(app, func(di.Resolver) (output.NaokifileRepository, error) {
		return deps.Platform.Naokifile, nil
	})
	AddScoped(app, func(r di.Resolver) (output.SessionStateRepository, error) {
		return sessionstaterepo.NewRepository(deps.PG, org(r)), nil
	})
	AddScoped(app, func(r di.Resolver) (output.InviteTokenRepository, error) {
		return inviterepo.NewRepository(deps.PG, org(r)), nil
	})
	AddScoped(app, func(r di.Resolver) (output.VCSRepositoryLinkRepository, error) {
		return linkrepo.NewRepository(deps.PG, org(r)), nil
	})
	AddScoped(app, func(r di.Resolver) (output.VCSLinkSetupRepository, error) {
		return linkrepo.NewSetupRepository(deps.PG, org(r)), nil
	})

	AddScoped(app, func(r di.Resolver) (output.PermissionEnforcer, error) {
		return permissionenforcer.New(
			deps.Platform.Organization,
			deps.Platform.OrgRole,
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.ProjectMemberRepository](r),
			deps.Platform.ProjectRole,
		), nil
	})

	AddScoped(app, func(r di.Resolver) (promptresolver.Service, error) {
		return promptresolver.NewService(
			di.MustGet[output.OrgAgentRepository](r),
			di.MustGet[output.OrgSkillRepository](r),
			di.MustGet[output.OrgDirectiveRepository](r),
		), nil
	})

	AddScoped(app, func(r di.Resolver) (interfaces.TicketEventAppendService, error) {
		return ticketeventappendsvc.NewService(di.MustGet[output.TicketEventRepository](r), deps.Broadcast), nil
	})

	AddScoped(app, func(r di.Resolver) (organizationinvitesvc.Service, error) {
		return organizationinvitesvc.NewService(di.MustGet[output.InviteTokenRepository](r)), nil
	})

	AddScoped(app, func(r di.Resolver) (*ticketMoveBundle, error) {
		tickets := di.MustGet[output.TicketRepository](r)
		trackers := di.MustGet[output.TicketTrackerRepository](r)
		eventAppend := di.MustGet[interfaces.TicketEventAppendService](r)
		var evalEnq *ticketmove.EvalEnqueuer
		if deps.JobsEnabled {
			evalEnq = ticketmove.NewEvalEnqueuer(
				tickets,
				di.MustGet[output.TicketAgentRepository](r),
				trackers,
				di.MustGet[output.VCSRepositoryLinkRepository](r),
				deps.JobDispatch,
				deps.JobsAgentic,
			)
		}
		base := ticketmove.NewTicketMoveService(
			trackers, tickets, deps.TxMgr, evalEnq,
			deps.Platform.OrgSubStatus, deps.JobDispatch, deps.Broadcast,
		)
		analyzer := dependencyanalyzer.New(dependencyanalyzer.Deps{
			Tickets:       tickets,
			Trackers:      trackers,
			Links:         di.MustGet[output.VCSRepositoryLinkRepository](r),
			Installations: deps.Platform.VCSInstallation,
			VCS:           deps.VCSRegistry,
			Events:        di.MustGet[output.TicketEventRepository](r),
			TicketMove:    base,
			EventAppend:   eventAppend,
			Logger:        deps.Logger,
		})
		base = ticketmove.WithEventLog(base, eventAppend)
		base = ticketmove.WithInProgressGuard(base, analyzer)
		return &ticketMoveBundle{Move: base, Analyzer: analyzer}, nil
	})
	AddScoped(app, func(r di.Resolver) (ticketmove.TicketMoveService, error) {
		return di.MustGet[*ticketMoveBundle](r).Move, nil
	})
	AddScoped(app, func(r di.Resolver) (dependencyanalyzer.Service, error) {
		return di.MustGet[*ticketMoveBundle](r).Analyzer, nil
	})

	AddScoped(app, func(r di.Resolver) (interfaces.ProjectsService, error) {
		base := declaredreqs.NewService(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			deps.Platform.Naokifile,
			deps.Parser,
			di.MustGet[output.VariableRepository](r),
			deps.VCSRegistry,
		)
		if deps.SupabaseIntegrationService != nil && deps.SupabaseIntegrationRepository != nil {
			base = declaredreqs.WithIntegrations(base, deps.SupabaseIntegrationService, deps.SupabaseIntegrationRepository, di.MustGet[input.CurrentOrganization](r))
		}
		return base, nil
	})

	if deps.Chat.Enabled || deps.Sessions.Enabled || deps.Agentic.Enabled {
		AddScoped(app, func(r di.Resolver) (interfaces.AssistantReadsService, error) {
			return assistantreads.NewService(
				di.MustGet[output.TicketRepository](r),
				di.MustGet[output.TicketTrackerRepository](r),
				di.MustGet[output.ProjectRepository](r),
				di.MustGet[output.TicketEventRepository](r),
				deps.Logger,
			), nil
		})
		AddScoped(app, func(r di.Resolver) (interfaces.AssistantStatusService, error) {
			return assistantstatus.NewService(
				di.MustGet[output.WorkStatusRepository](r),
				conversationHistory{deps.Conversations},
				deps.Platform.Account,
				deps.Logger,
			), nil
		})
		registerAssistantWrites(app, deps)
	}

	registerOrgInviteUseCases(app, deps)
	registerBillingUseCases(app, deps)
	registerCatalogUseCases(app, deps)
	registerProjectUseCases(app, deps)
	registerTicketUseCases(app, deps)
	registerRepoFileService(app, deps)
	registerEnvironmentUseCases(app, deps, org)
	if deps.Chat.Enabled {
		registerChatUseCases(app, deps)
	}
	if deps.Sessions.Enabled {
		registerSessionUseCases(app, deps)
	}
	if deps.Agentic.Enabled {
		registerAgenticUseCases(app, deps)
	}
	if deps.ObjectStorage != nil {
		registerStorageUseCases(app, deps)
	} else {
		AddScoped(app, func(di.Resolver) (interfaces.MessageAttachmentsService, error) {
			return messageattachments.NoopService{}, nil
		})
	}
	AddScoped(app, func(di.Resolver) (interfaces.LLMCapabilitiesService, error) {
		return llmcapabilities.NewService(deps.PricingCatalog), nil
	})
	AddScoped(app, func(di.Resolver) (interfaces.ModelPolicyService, error) {
		return modelpolicy.NewService(deps.Platform.LLMOrgModel, deps.Platform.LLMOrgCredential), nil
	})

	registerMemory(app, deps)

	return nil
}

// imagesOrNoop returns the configured object storage service, or a noop when
// storage is disabled, so read-path use cases (org detail, member/agent lists)
// never receive a nil image port (RUC-03). The noop yields no signed URLs,
// matching "storage off → no image URLs" without scattering nil checks.
func imagesOrNoop(s interfaces.ObjectStorageService) interfaces.ObjectStorageService {
	if s == nil {
		return objectstorage.NoopService{}
	}
	return s
}
