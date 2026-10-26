package composition

import (
	"context"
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
	messageattachmentrepo "naokiagents/service/adapters/repositories/messageattachmentrepository/postgresql"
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
	agenticprompt "naokiagents/service/core/application/library/agenticprompt"
	nfworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace"
	agenticagent "naokiagents/service/core/application/services/agenticagent"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	agentloophatsu "naokiagents/service/core/application/services/agentloop/engines/hatsu"
	entitlements "naokiagents/service/core/application/services/billing/entitlements"
	assistantplan "naokiagents/service/core/application/services/chat/assistantplan"
	assistantreads "naokiagents/service/core/application/services/chat/assistantreads"
	assistantstatus "naokiagents/service/core/application/services/chat/assistantstatus"
	assistantwrites "naokiagents/service/core/application/services/chat/assistantwrites"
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
	sessionagent "naokiagents/service/core/application/services/sessionagent"
	persistagent "naokiagents/service/core/application/services/sessions/persistagent"
	statekeeper "naokiagents/service/core/application/services/sessions/statekeeper"
	"naokiagents/service/core/application/services/sessions/turngate"
	objectstorage "naokiagents/service/core/application/services/storage/objectstorage"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	ticketeventappendsvc "naokiagents/service/core/application/services/tickets/ticketeventappend"
	startcheckout "naokiagents/service/core/application/usecases/billing/capabilities/checkout/start"
	startportal "naokiagents/service/core/application/usecases/billing/capabilities/portal/start"
	getentitlement "naokiagents/service/core/application/usecases/billing/resources/entitlements/get"
	getsubscription "naokiagents/service/core/application/usecases/billing/resources/subscriptions/get"
	sendchatmessage "naokiagents/service/core/application/usecases/chat/capabilities/messages/send"
	archiveconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/archive"
	createconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/create"
	getconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/get"
	listconversations "naokiagents/service/core/application/usecases/chat/resources/conversations/list"
	updateconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/update"
	getchatmessage "naokiagents/service/core/application/usecases/chat/resources/messages/get"
	listchatmessages "naokiagents/service/core/application/usecases/chat/resources/messages/list"
	rebootenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/reboot"
	acceptinvite "naokiagents/service/core/application/usecases/organizations/capabilities/invites/accept"
	createagent "naokiagents/service/core/application/usecases/organizations/resources/agents/create"
	deleteagent "naokiagents/service/core/application/usecases/organizations/resources/agents/delete"
	getagent "naokiagents/service/core/application/usecases/organizations/resources/agents/get"
	getagentavatar "naokiagents/service/core/application/usecases/organizations/resources/agents/getavatar"
	linkagentskill "naokiagents/service/core/application/usecases/organizations/resources/agents/linkskill"
	listagents "naokiagents/service/core/application/usecases/organizations/resources/agents/list"
	removeagentavatar "naokiagents/service/core/application/usecases/organizations/resources/agents/removeavatar"
	setagentavatar "naokiagents/service/core/application/usecases/organizations/resources/agents/setavatar"
	unlinkagentskill "naokiagents/service/core/application/usecases/organizations/resources/agents/unlinkskill"
	updateagent "naokiagents/service/core/application/usecases/organizations/resources/agents/update"
	createdirective "naokiagents/service/core/application/usecases/organizations/resources/directives/create"
	deletedirective "naokiagents/service/core/application/usecases/organizations/resources/directives/delete"
	getdirective "naokiagents/service/core/application/usecases/organizations/resources/directives/get"
	listorgdirectives "naokiagents/service/core/application/usecases/organizations/resources/directives/list"
	updatedirective "naokiagents/service/core/application/usecases/organizations/resources/directives/update"
	cancelinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/cancel"
	createinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/create"
	listinvites "naokiagents/service/core/application/usecases/organizations/resources/invites/list"
	previewinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/preview"
	listorganizationmembers "naokiagents/service/core/application/usecases/organizations/resources/members/list"
	removeorganizationmember "naokiagents/service/core/application/usecases/organizations/resources/members/remove"
	updateorganizationmember "naokiagents/service/core/application/usecases/organizations/resources/members/update"
	deleteorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/delete"
	getorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/get"
	getlogo "naokiagents/service/core/application/usecases/organizations/resources/organizations/getlogo"
	removelogo "naokiagents/service/core/application/usecases/organizations/resources/organizations/removelogo"
	setlogo "naokiagents/service/core/application/usecases/organizations/resources/organizations/setlogo"
	updateorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/update"
	createskill "naokiagents/service/core/application/usecases/organizations/resources/skills/create"
	deleteskill "naokiagents/service/core/application/usecases/organizations/resources/skills/delete"
	getskill "naokiagents/service/core/application/usecases/organizations/resources/skills/get"
	listskills "naokiagents/service/core/application/usecases/organizations/resources/skills/list"
	updateskill "naokiagents/service/core/application/usecases/organizations/resources/skills/update"
	createbacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/create"
	generatebacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/generate"
	listactivejobs "naokiagents/service/core/application/usecases/projects/capabilities/jobs/listactive"
	mcpinspect "naokiagents/service/core/application/usecases/projects/capabilities/mcp/inspect"
	mcpoauthcomplete "naokiagents/service/core/application/usecases/projects/capabilities/mcpoauth/complete"
	mcpoauthstart "naokiagents/service/core/application/usecases/projects/capabilities/mcpoauth/start"
	provisionsupabasebranch "naokiagents/service/core/application/usecases/projects/capabilities/supabaseticketbranches/provision"
	mcpdelete "naokiagents/service/core/application/usecases/projects/resources/mcpservers/delete"
	mcplink "naokiagents/service/core/application/usecases/projects/resources/mcpservers/link"
	mcplist "naokiagents/service/core/application/usecases/projects/resources/mcpservers/list"
	mcpunlink "naokiagents/service/core/application/usecases/projects/resources/mcpservers/unlink"
	mcpupsert "naokiagents/service/core/application/usecases/projects/resources/mcpservers/upsert"
	addprojectmember "naokiagents/service/core/application/usecases/projects/resources/members/add"
	listprojectmembers "naokiagents/service/core/application/usecases/projects/resources/members/list"
	removeprojectmember "naokiagents/service/core/application/usecases/projects/resources/members/remove"
	updateprojectmember "naokiagents/service/core/application/usecases/projects/resources/members/update"
	createproject "naokiagents/service/core/application/usecases/projects/resources/projects/create"
	deleteproject "naokiagents/service/core/application/usecases/projects/resources/projects/delete"
	getproject "naokiagents/service/core/application/usecases/projects/resources/projects/get"
	listprojects "naokiagents/service/core/application/usecases/projects/resources/projects/list"
	updateproject "naokiagents/service/core/application/usecases/projects/resources/projects/update"
	listprojectroles "naokiagents/service/core/application/usecases/projects/resources/roles/list"
	varsdelete "naokiagents/service/core/application/usecases/projects/resources/variables/delete"
	varslist "naokiagents/service/core/application/usecases/projects/resources/variables/list"
	varsupsert "naokiagents/service/core/application/usecases/projects/resources/variables/upsert"
	answeragenticmessage "naokiagents/service/core/application/usecases/tickets/capabilities/agentic/answer"
	sendagenticmessage "naokiagents/service/core/application/usecases/tickets/capabilities/agentic/send"
	getboard "naokiagents/service/core/application/usecases/tickets/capabilities/board/get"
	branchstatus "naokiagents/service/core/application/usecases/tickets/capabilities/branchstatus/get"
	gitsyncenqueue "naokiagents/service/core/application/usecases/tickets/capabilities/gitsync/enqueue"
	publishticket "naokiagents/service/core/application/usecases/tickets/capabilities/publishticket"
	setrunmode "naokiagents/service/core/application/usecases/tickets/capabilities/runtimevars/setrunmode"
	setvaluetarget "naokiagents/service/core/application/usecases/tickets/capabilities/runtimevars/setvaluetarget"
	answersessionmessage "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/answer"
	enqueuesession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/enqueue"
	forksession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/fork"
	interruptsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/interrupt"
	pressuresession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/pressure"
	rewindsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/rewind"
	sendsessionmessage "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/send"
	transitionsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/transition"
	versionmarks "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/versionmarks"
	listactionbindings "naokiagents/service/core/application/usecases/tickets/resources/actionbindings/list"
	upsertactionbindings "naokiagents/service/core/application/usecases/tickets/resources/actionbindings/upsert"
	listactionruns "naokiagents/service/core/application/usecases/tickets/resources/actionruns/list"
	uploadattachment "naokiagents/service/core/application/usecases/tickets/resources/attachments/upload"
	createcommentpinmessage "naokiagents/service/core/application/usecases/tickets/resources/commentpinmessages/create"
	createcommentpin "naokiagents/service/core/application/usecases/tickets/resources/commentpins/create"
	deletecommentpin "naokiagents/service/core/application/usecases/tickets/resources/commentpins/delete"
	listcommentpins "naokiagents/service/core/application/usecases/tickets/resources/commentpins/list"
	updatecommentpin "naokiagents/service/core/application/usecases/tickets/resources/commentpins/update"
	listevents "naokiagents/service/core/application/usecases/tickets/resources/events/list"
	addlabel "naokiagents/service/core/application/usecases/tickets/resources/labels/add"
	listlabels "naokiagents/service/core/application/usecases/tickets/resources/labels/list"
	removelabel "naokiagents/service/core/application/usecases/tickets/resources/labels/remove"
	assignmember "naokiagents/service/core/application/usecases/tickets/resources/members/assign"
	listmembers "naokiagents/service/core/application/usecases/tickets/resources/members/list"
	unassignmember "naokiagents/service/core/application/usecases/tickets/resources/members/unassign"
	createmessage "naokiagents/service/core/application/usecases/tickets/resources/messages/create"
	listmessages "naokiagents/service/core/application/usecases/tickets/resources/messages/list"
	addrelation "naokiagents/service/core/application/usecases/tickets/resources/relations/add"
	listrelations "naokiagents/service/core/application/usecases/tickets/resources/relations/list"
	removerelation "naokiagents/service/core/application/usecases/tickets/resources/relations/remove"
	deletesessioninbound "naokiagents/service/core/application/usecases/tickets/resources/sessioninbounds/delete"
	listsessioninbounds "naokiagents/service/core/application/usecases/tickets/resources/sessioninbounds/list"
	updatesessioninbound "naokiagents/service/core/application/usecases/tickets/resources/sessioninbounds/update"
	createsession "naokiagents/service/core/application/usecases/tickets/resources/sessions/create"
	getsession "naokiagents/service/core/application/usecases/tickets/resources/sessions/get"
	listsessions "naokiagents/service/core/application/usecases/tickets/resources/sessions/list"
	createthread "naokiagents/service/core/application/usecases/tickets/resources/threads/create"
	deletethread "naokiagents/service/core/application/usecases/tickets/resources/threads/delete"
	listthreads "naokiagents/service/core/application/usecases/tickets/resources/threads/list"
	updatethread "naokiagents/service/core/application/usecases/tickets/resources/threads/update"
	createticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/create"
	deleteticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/delete"
	getticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/get"
	listtickets "naokiagents/service/core/application/usecases/tickets/resources/tickets/list"
	updateticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/update"
	deletetracker "naokiagents/service/core/application/usecases/tickets/resources/trackers/delete"
	gettracker "naokiagents/service/core/application/usecases/tickets/resources/trackers/get"
	listtrackers "naokiagents/service/core/application/usecases/tickets/resources/trackers/list"
	overlaysdelete "naokiagents/service/core/application/usecases/tickets/resources/variableoverlays/delete"
	overlayslist "naokiagents/service/core/application/usecases/tickets/resources/variableoverlays/list"
	overlaysupsert "naokiagents/service/core/application/usecases/tickets/resources/variableoverlays/upsert"
	startoauth "naokiagents/service/core/application/usecases/vcs/capabilities/oauth/start"
	listinstallations "naokiagents/service/core/application/usecases/vcs/resources/installations/list"
	createlink "naokiagents/service/core/application/usecases/vcs/resources/links/create"
	listrepolinks "naokiagents/service/core/application/usecases/vcs/resources/links/list"
	initializerepo "naokiagents/service/core/application/usecases/vcs/resources/repositories/initialize"
	listforinstallation "naokiagents/service/core/application/usecases/vcs/resources/repositories/listforinstallation"
	buildimage "naokiagents/service/core/application/usecases/workspace/capabilities/images/build"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
	"naokiagents/service/infrastructure/postgresql"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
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

func registerBillingUseCases(app *App, deps RegisterDeps) {
	AddScoped(app, func(r di.Resolver) (interfaces.EntitlementsService, error) {
		return entitlements.NewService(
			deps.BillingEnabled,
			deps.BillingDefaultPlanCode,
			deps.Platform.BillingPlan,
			deps.Platform.BillingSubscription,
			deps.Platform.BillingOverride,
			deps.Platform.Organization,
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			di.MustGet[output.TicketRepository](r),
			deps.Platform.Thread,
			di.MustGet[output.MCPServerRepository](r),
			deps.Platform.LLMOrgCredential,
			deps.Platform.EnvironmentUsage,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*getentitlement.UseCase, error) {
		return getentitlement.NewUseCase(
			di.MustGet[interfaces.EntitlementsService](r),
			di.MustGet[input.CurrentOrganization](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*getsubscription.UseCase, error) {
		return getsubscription.NewUseCase(
			deps.Platform.BillingSubscription,
			di.MustGet[input.CurrentOrganization](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*startcheckout.UseCase, error) {
		return startcheckout.NewUseCase(
			di.MustGet[input.CurrentOrganization](r),
			deps.Platform.Organization,
			deps.Platform.BillingPlan,
			deps.Platform.BillingSubscription,
			deps.BillingProvider,
			deps.CheckoutSuccessURL,
			deps.CheckoutCancelURL,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*startportal.UseCase, error) {
		return startportal.NewUseCase(
			di.MustGet[input.CurrentOrganization](r),
			deps.Platform.BillingSubscription,
			deps.BillingProvider,
			deps.PortalReturnURL,
		), nil
	})
}

// registerStorageUseCases registers the org-scoped image use cases (org logo,
// agent avatar). Account avatars are auth tier and wired as singletons in
// WireInfra. Only called when object storage is enabled.
func registerStorageUseCases(app *App, deps RegisterDeps) {
	AddScoped(app, func(r di.Resolver) (output.MessageAttachmentRepository, error) {
		return messageattachmentrepo.NewRepository(deps.PG, di.MustGet[input.CurrentOrganization](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (interfaces.MessageAttachmentsService, error) {
		return messageattachments.NewService(
			deps.ObjectStorage,
			di.MustGet[output.MessageAttachmentRepository](r),
			di.MustGet[interfaces.LLMCapabilitiesService](r),
			deps.TxMgr,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*uploadattachment.UseCase, error) {
		return uploadattachment.NewUseCase(
			deps.ObjectStorage,
			deps.BucketRepo,
			di.MustGet[output.TicketRepository](r),
			di.MustGet[input.CurrentOrganization](r),
		), nil
	})

	// output.AgentAvatarPointer is registered in registerCatalogUseCases (always),
	// so the agents list can embed signed URLs whether or not storage is enabled.
	AddScoped(app, func(r di.Resolver) (*setlogo.UseCase, error) {
		return setlogo.NewUseCase(deps.ObjectStorage, deps.BucketRepo, deps.OrgLogoPointer, di.MustGet[input.CurrentOrganization](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*getlogo.UseCase, error) {
		return getlogo.NewUseCase(deps.ObjectStorage, deps.OrgLogoPointer, di.MustGet[input.CurrentOrganization](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*removelogo.UseCase, error) {
		return removelogo.NewUseCase(deps.ObjectStorage, deps.OrgLogoPointer, di.MustGet[input.CurrentOrganization](r)), nil
	})

	AddScoped(app, func(r di.Resolver) (*setagentavatar.UseCase, error) {
		return setagentavatar.NewUseCase(deps.ObjectStorage, deps.BucketRepo, di.MustGet[output.OrgAgentRepository](r), di.MustGet[output.AgentAvatarPointer](r), di.MustGet[input.CurrentOrganization](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*getagentavatar.UseCase, error) {
		return getagentavatar.NewUseCase(deps.ObjectStorage, di.MustGet[output.AgentAvatarPointer](r), di.MustGet[input.CurrentOrganization](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*removeagentavatar.UseCase, error) {
		return removeagentavatar.NewUseCase(deps.ObjectStorage, di.MustGet[output.AgentAvatarPointer](r), di.MustGet[input.CurrentOrganization](r)), nil
	})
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

func registerOrgInviteUseCases(app *App, deps RegisterDeps) {
	AddScoped(app, func(r di.Resolver) (*getorganization.UseCase, error) {
		return getorganization.NewUseCase(
			deps.Platform.Organization,
			deps.OrgLogoPointer,
			imagesOrNoop(deps.ObjectStorage),
			di.MustGet[input.CurrentOrganization](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*updateorganization.UseCase, error) {
		return updateorganization.NewUseCase(deps.Platform.Organization, di.MustGet[input.CurrentOrganization](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*deleteorganization.UseCase, error) {
		return deleteorganization.NewUseCase(deps.Platform.Organization, di.MustGet[input.CurrentOrganization](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*listorganizationmembers.UseCase, error) {
		return listorganizationmembers.NewUseCase(
			deps.Platform.Organization,
			deps.Platform.Account,
			deps.AccountAvatarPointer,
			imagesOrNoop(deps.ObjectStorage),
			di.MustGet[input.CurrentOrganization](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*updateorganizationmember.UseCase, error) {
		return updateorganizationmember.NewUseCase(deps.Platform.Organization, di.MustGet[input.CurrentOrganization](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*listinvites.UseCase, error) {
		return listinvites.NewUseCase(di.MustGet[output.InviteTokenRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*createinvite.UseCase, error) {
		var inviteDispatch interfaces.JobDispatchService
		if deps.InviteEmailDispatch {
			inviteDispatch = deps.JobDispatch
		}
		return createinvite.NewUseCase(
			deps.Platform.OrgRole,
			di.MustGet[output.InviteTokenRepository](r),
			inviteDispatch,
			deps.TxMgr,
			di.MustGet[input.CurrentOrganization](r),
			di.MustGet[interfaces.EntitlementsService](r),
			deps.OrganizationInvitationCallback,
			deps.SMTPOutboundFrom,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*previewinvite.UseCase, error) {
		return previewinvite.NewUseCase(
			di.MustGet[organizationinvitesvc.Service](r),
			deps.Platform.Organization,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*cancelinvite.UseCase, error) {
		return cancelinvite.NewUseCase(di.MustGet[output.InviteTokenRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*acceptinvite.UseCase, error) {
		return acceptinvite.NewUseCase(
			deps.Platform.Organization,
			di.MustGet[organizationinvitesvc.Service](r),
			di.MustGet[output.InviteTokenRepository](r),
			deps.TxMgr,
			di.MustGet[interfaces.EntitlementsService](r),
			deps.Subscriptions,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*removeorganizationmember.UseCase, error) {
		return removeorganizationmember.NewUseCase(
			deps.Platform.Organization,
			di.MustGet[output.ProjectMemberRepository](r),
			deps.TxMgr,
			di.MustGet[input.CurrentOrganization](r),
			deps.Subscriptions,
		), nil
	})
}

func registerCatalogUseCases(app *App, deps RegisterDeps) {
	// The agent avatar pointer is a plain DB accessor (org_agents.avatar_object_id)
	// with no storage dependency, so it is registered here (always) rather than in
	// the storage-gated block: the agents list embeds signed avatar URLs (D-27)
	// only when ObjectStorage is present, but must resolve the pointer regardless.
	AddScoped(app, func(r di.Resolver) (output.AgentAvatarPointer, error) {
		return orgagentrepo.NewRepository(deps.PG, di.MustGet[input.CurrentOrganization](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*listagents.UseCase, error) {
		return listagents.NewUseCase(
			di.MustGet[output.OrgAgentRepository](r),
			di.MustGet[output.AgentAvatarPointer](r),
			imagesOrNoop(deps.ObjectStorage),
			di.MustGet[input.CurrentOrganization](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*getagent.UseCase, error) {
		return getagent.NewUseCase(di.MustGet[output.OrgAgentRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*createagent.UseCase, error) {
		return createagent.NewUseCase(di.MustGet[output.OrgAgentRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*updateagent.UseCase, error) {
		return updateagent.NewUseCase(di.MustGet[output.OrgAgentRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*deleteagent.UseCase, error) {
		return deleteagent.NewUseCase(di.MustGet[output.OrgAgentRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*linkagentskill.UseCase, error) {
		return linkagentskill.NewUseCase(
			di.MustGet[output.OrgAgentRepository](r),
			di.MustGet[output.OrgSkillRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*unlinkagentskill.UseCase, error) {
		return unlinkagentskill.NewUseCase(di.MustGet[output.OrgAgentRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*listskills.UseCase, error) {
		return listskills.NewUseCase(di.MustGet[output.OrgSkillRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*getskill.UseCase, error) {
		return getskill.NewUseCase(di.MustGet[output.OrgSkillRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*createskill.UseCase, error) {
		return createskill.NewUseCase(di.MustGet[output.OrgSkillRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*updateskill.UseCase, error) {
		return updateskill.NewUseCase(di.MustGet[output.OrgSkillRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*deleteskill.UseCase, error) {
		return deleteskill.NewUseCase(di.MustGet[output.OrgSkillRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*listorgdirectives.UseCase, error) {
		return listorgdirectives.NewUseCase(di.MustGet[output.OrgDirectiveRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*getdirective.UseCase, error) {
		return getdirective.NewUseCase(di.MustGet[output.OrgDirectiveRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*createdirective.UseCase, error) {
		return createdirective.NewUseCase(di.MustGet[output.OrgDirectiveRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*updatedirective.UseCase, error) {
		return updatedirective.NewUseCase(di.MustGet[output.OrgDirectiveRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*deletedirective.UseCase, error) {
		return deletedirective.NewUseCase(di.MustGet[output.OrgDirectiveRepository](r)), nil
	})
}

func registerProjectUseCases(app *App, deps RegisterDeps) {
	AddScoped(app, func(r di.Resolver) (*listprojectmembers.UseCase, error) {
		return listprojectmembers.NewUseCase(di.MustGet[output.ProjectMemberRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*addprojectmember.UseCase, error) {
		return addprojectmember.NewUseCase(
			di.MustGet[output.ProjectMemberRepository](r),
			deps.Platform.ProjectRole,
			deps.Platform.Organization,
			di.MustGet[output.ProjectRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*updateprojectmember.UseCase, error) {
		return updateprojectmember.NewUseCase(
			di.MustGet[output.ProjectMemberRepository](r),
			deps.Platform.ProjectRole,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*removeprojectmember.UseCase, error) {
		return removeprojectmember.NewUseCase(di.MustGet[output.ProjectMemberRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*listprojectroles.UseCase, error) {
		return listprojectroles.NewUseCase(deps.Platform.ProjectRole), nil
	})
	AddScoped(app, func(r di.Resolver) (*createproject.UseCase, error) {
		return createproject.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[input.CurrentOrganization](r),
			di.MustGet[interfaces.EntitlementsService](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listprojects.UseCase, error) {
		return listprojects.NewUseCase(di.MustGet[output.ProjectRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*getproject.UseCase, error) {
		return getproject.NewUseCase(di.MustGet[output.ProjectRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*updateproject.UseCase, error) {
		return updateproject.NewUseCase(di.MustGet[output.ProjectRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*deleteproject.UseCase, error) {
		return deleteproject.NewUseCase(di.MustGet[output.ProjectRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*listactivejobs.UseCase, error) {
		return listactivejobs.NewUseCase(
			deps.Platform.JobQueue,
			di.MustGet[output.VCSRepositoryLinkRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*varslist.UseCase, error) {
		return varslist.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			di.MustGet[output.VariableRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*varsupsert.UseCase, error) {
		args := []output.IntegrationResourceRepository{}
		if deps.SupabaseIntegrationRepository != nil {
			args = append(args, deps.SupabaseIntegrationRepository)
		}
		return varsupsert.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			di.MustGet[output.VariableRepository](r), args...,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*varsdelete.UseCase, error) {
		return varsdelete.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			di.MustGet[output.VariableRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*mcplist.UseCase, error) {
		return mcplist.NewUseCase(
			di.MustGet[output.MCPServerRepository](r),
			di.MustGet[output.MCPConnectionStore](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*mcpinspect.UseCase, error) {
		// Provider may be nil when the kill-switch is off; the use case
		// reports "unreachable" rather than dialing.
		return mcpinspect.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[interfaces.MCPServersService](r),
			deps.MCPProvider,
		), nil
	})
	if deps.MCPOAuthClient != nil && deps.MCPOAuthSigner != nil {
		AddScoped(app, func(r di.Resolver) (*mcpoauthstart.UseCase, error) {
			return mcpoauthstart.NewUseCase(
				di.MustGet[output.ProjectRepository](r),
				di.MustGet[output.MCPServerRepository](r),
				deps.MCPOAuthClient,
				di.MustGet[output.MCPConnectionStore](r),
				deps.MCPOAuthSigner,
				deps.MCPOAuthRedirectURI,
			), nil
		})
		AddScoped(app, func(r di.Resolver) (*mcpoauthcomplete.UseCase, error) {
			return mcpoauthcomplete.NewUseCase(
				di.MustGet[output.ProjectRepository](r),
				di.MustGet[output.MCPServerRepository](r),
				deps.MCPOAuthClient,
				di.MustGet[output.MCPConnectionStore](r),
				deps.MCPOAuthSigner,
				deps.MCPOAuthRedirectURI,
			), nil
		})
	}
	AddScoped(app, func(r di.Resolver) (*mcpupsert.UseCase, error) {
		uc := mcpupsert.NewUseCase(
			di.MustGet[output.MCPServerRepository](r),
			di.MustGet[input.CurrentOrganization](r),
			di.MustGet[interfaces.EntitlementsService](r),
		)
		// The discovery probe needs both ports; without OAuth wired, upsert
		// stays I/O-free.
		if deps.MCPOAuthClient != nil {
			if store, err := di.Get[output.MCPConnectionStore](r); err == nil {
				uc = uc.WithOAuthProbe(deps.MCPOAuthClient, store)
			}
		}
		return uc, nil
	})
	AddScoped(app, func(r di.Resolver) (*mcpdelete.UseCase, error) {
		return mcpdelete.NewUseCase(di.MustGet[output.MCPServerRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*mcplink.UseCase, error) {
		return mcplink.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.MCPServerRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*mcpunlink.UseCase, error) {
		return mcpunlink.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.MCPServerRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*createbacklog.UseCase, error) {
		var initializeRepo *initializerepo.UseCase
		if uc, err := di.Get[*initializerepo.UseCase](r); err == nil {
			initializeRepo = uc
		}
		return createbacklog.NewUseCase(
			di.MustGet[*createproject.UseCase](r),
			di.MustGet[*createticket.UseCase](r),
			di.MustGet[*createagent.UseCase](r),
			di.MustGet[*createskill.UseCase](r),
			di.MustGet[*linkagentskill.UseCase](r),
			di.MustGet[*mcplink.UseCase](r),
			di.MustGet[output.TicketTrackerRepository](r),
			deps.Platform.Template,
			initializeRepo,
		), nil
	})
}

func registerTicketUseCases(app *App, deps RegisterDeps) {
	if deps.SupabaseIntegrationService != nil {
		AddScoped(app, func(di.Resolver) (*provisionsupabasebranch.UseCase, error) {
			return provisionsupabasebranch.NewUseCase(deps.SupabaseIntegrationService), nil
		})
	}
	AddScoped(app, func(r di.Resolver) (*listtrackers.UseCase, error) {
		return listtrackers.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listactionruns.UseCase, error) {
		return listactionruns.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.ActionRunRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listactionbindings.UseCase, error) {
		return listactionbindings.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.ActionBindingRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*upsertactionbindings.UseCase, error) {
		return upsertactionbindings.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.ActionBindingRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*gettracker.UseCase, error) {
		return gettracker.NewUseCase(di.MustGet[output.TicketTrackerRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*deletetracker.UseCase, error) {
		return deletetracker.NewUseCase(di.MustGet[output.TicketTrackerRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*createticket.UseCase, error) {
		return createticket.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.TicketAgentRepository](r),
			di.MustGet[output.OrgAgentRepository](r),
			deps.Broadcast,
			di.MustGet[interfaces.EntitlementsService](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*getticket.UseCase, error) {
		return getticket.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listtickets.UseCase, error) {
		return listtickets.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*getboard.UseCase, error) {
		return getboard.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.ProjectMemberRepository](r),
			deps.Platform.ProjectRole,
			di.MustGet[output.PermissionEnforcer](r),
			deps.Platform.Thread,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*deleteticket.UseCase, error) {
		return deleteticket.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketVariableOverlayRepository](r),
			deps.TxMgr,
			deps.Broadcast,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*addlabel.UseCase, error) {
		return addlabel.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*removelabel.UseCase, error) {
		return removelabel.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listlabels.UseCase, error) {
		return listlabels.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*addrelation.UseCase, error) {
		return addrelation.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			deps.Broadcast,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*removerelation.UseCase, error) {
		return removerelation.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			deps.Broadcast,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listrelations.UseCase, error) {
		return listrelations.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*createthread.UseCase, error) {
		return createthread.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[interfaces.EntitlementsService](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*deletethread.UseCase, error) {
		return deletethread.NewUseCase(
			di.MustGet[output.TicketRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*updatethread.UseCase, error) {
		return updatethread.NewUseCase(
			di.MustGet[output.TicketRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listthreads.UseCase, error) {
		return listthreads.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*overlayslist.UseCase, error) {
		return overlayslist.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketVariableOverlayRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*overlaysupsert.UseCase, error) {
		return overlaysupsert.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			di.MustGet[output.TicketVariableOverlayRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*overlaysdelete.UseCase, error) {
		return overlaysdelete.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketVariableOverlayRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*setvaluetarget.UseCase, error) {
		return setvaluetarget.NewUseCase(di.MustGet[output.TicketRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*setrunmode.UseCase, error) {
		return setrunmode.NewUseCase(di.MustGet[output.TicketRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*listevents.UseCase, error) {
		return listevents.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketEventRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*createmessage.UseCase, error) {
		return createmessage.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			deps.Broadcast,
			di.MustGet[interfaces.MessageAttachmentsService](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listmessages.UseCase, error) {
		return listmessages.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[interfaces.MessageAttachmentsService](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*createcommentpin.UseCase, error) {
		return createcommentpin.NewUseCase(di.MustGet[output.CommentPinRepository](r), deps.Broadcast), nil
	})
	AddScoped(app, func(r di.Resolver) (*listcommentpins.UseCase, error) {
		return listcommentpins.NewUseCase(di.MustGet[output.CommentPinRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*updatecommentpin.UseCase, error) {
		return updatecommentpin.NewUseCase(di.MustGet[output.CommentPinRepository](r), deps.Broadcast), nil
	})
	AddScoped(app, func(r di.Resolver) (*deletecommentpin.UseCase, error) {
		return deletecommentpin.NewUseCase(di.MustGet[output.CommentPinRepository](r), deps.Broadcast), nil
	})
	AddScoped(app, func(r di.Resolver) (*createcommentpinmessage.UseCase, error) {
		return createcommentpinmessage.NewUseCase(di.MustGet[output.CommentPinRepository](r), deps.Broadcast), nil
	})
	AddScoped(app, func(r di.Resolver) (*updateticket.UseCase, error) {
		return updateticket.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketAgentRepository](r),
			di.MustGet[output.OrgAgentRepository](r),
			di.MustGet[ticketmove.TicketMoveService](r),
			deps.TxMgr,
			deps.Platform.JobQueue,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*assignmember.UseCase, error) {
		return assignmember.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.ProjectMemberRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			deps.Broadcast,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*unassignmember.UseCase, error) {
		return unassignmember.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			deps.Broadcast,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listmembers.UseCase, error) {
		return listmembers.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*publishticket.UseCase, error) {
		uc := publishticket.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketEventRepository](r),
			deps.VCSRegistry,
			di.MustGet[ticketmove.TicketMoveService](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			deps.Platform.VCSInstallation,
		)
		if deps.JobDispatch != nil {
			uc = uc.WithActionRuns(
				di.MustGet[output.ActionRunRepository](r),
				di.MustGet[output.ActionBindingRepository](r),
				deps.JobDispatch,
			)
		}
		return uc, nil
	})
	AddScoped(app, func(r di.Resolver) (*branchstatus.UseCase, error) {
		return branchstatus.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketEventRepository](r),
			deps.VCSRegistry,
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			deps.Platform.VCSInstallation,
		), nil
	})
	if deps.JobDispatch != nil {
		AddScoped(app, func(r di.Resolver) (*gitsyncenqueue.UseCase, error) {
			return gitsyncenqueue.NewUseCase(
				di.MustGet[output.TicketRepository](r),
				di.MustGet[output.TicketTrackerRepository](r),
				deps.JobDispatch,
			), nil
		})
	}
}

// registerAssistantWrites registers the write-tool service shared by chat,
// sessions and agentic. The three differ in which surface they ask for
// (Tools / SessionTools / TicketTools), not in what is wired: the use cases are
// registered unconditionally, and a partial dependency set would leave a session
// unable to author agents and skills.
//
// Write tools delegate to the org-scoped use cases resolved from the same
// scope, so they inherit the request's organization automatically. Optional
// hosted-VCS use cases are wired only when configured; the GitHub tools then
// report "not configured" instead of panicking.
func registerAssistantWrites(app *App, deps RegisterDeps) {
	AddScoped(app, func(r di.Resolver) (interfaces.AssistantWritesService, error) {
		createSession := di.MustGet[*createsession.UseCase](r)
		wd := assistantwrites.Deps{
			CreateTicket: di.MustGet[*createticket.UseCase](r),
			CreateSession: assistantwrites.StartSessionFunc(func(ctx context.Context, cmd assistantwrites.StartSessionCommand) (assistantwrites.StartSessionResponse, error) {
				created, err := createSession.Execute(ctx, createsession.Command{
					AccountID: cmd.AccountID, ProjectID: cmd.ProjectID, Name: cmd.Name, Description: cmd.Description,
				})
				return assistantwrites.StartSessionResponse{ID: created.ID, Name: created.Name}, err
			}),
			UpdateTicket:    di.MustGet[*updateticket.UseCase](r),
			DeleteTicket:    di.MustGet[*deleteticket.UseCase](r),
			TicketMove:      di.MustGet[ticketmove.TicketMoveService](r),
			Tickets:         di.MustGet[output.TicketRepository](r),
			Trackers:        di.MustGet[output.TicketTrackerRepository](r),
			Permissions:     di.MustGet[output.PermissionEnforcer](r),
			Conversations:   deps.Conversations,
			OrganizationID:  di.MustGet[input.CurrentOrganization](r).ID(),
			CreateProject:   di.MustGet[*createproject.UseCase](r),
			UpdateProject:   di.MustGet[*updateproject.UseCase](r),
			DeleteProject:   di.MustGet[*deleteproject.UseCase](r),
			ListProjects:    di.MustGet[*listprojects.UseCase](r),
			Projects:        di.MustGet[output.ProjectRepository](r),
			Templates:       deps.Platform.Template,
			CreateAgent:     di.MustGet[*createagent.UseCase](r),
			UpdateAgent:     di.MustGet[*updateagent.UseCase](r),
			DeleteAgent:     di.MustGet[*deleteagent.UseCase](r),
			ListAgents:      di.MustGet[*listagents.UseCase](r),
			LinkSkill:       di.MustGet[*linkagentskill.UseCase](r),
			UnlinkSkill:     di.MustGet[*unlinkagentskill.UseCase](r),
			CreateDirective: di.MustGet[*createdirective.UseCase](r),
			UpdateDirective: di.MustGet[*updatedirective.UseCase](r),
			DeleteDirective: di.MustGet[*deletedirective.UseCase](r),
			ListDirectives:  di.MustGet[*listorgdirectives.UseCase](r),
			CreateSkill:     di.MustGet[*createskill.UseCase](r),
			UpdateSkill:     di.MustGet[*updateskill.UseCase](r),
			DeleteSkill:     di.MustGet[*deleteskill.UseCase](r),
			ListSkills:      di.MustGet[*listskills.UseCase](r),
			UpsertMCPServer: di.MustGet[*mcpupsert.UseCase](r),
			DeleteMCPServer: di.MustGet[*mcpdelete.UseCase](r),
			ListMCPServers:  di.MustGet[*mcplist.UseCase](r),
			LinkMCPServer:   di.MustGet[*mcplink.UseCase](r),
			UnlinkMCPServer: di.MustGet[*mcpunlink.UseCase](r),
			Log:             deps.Logger,
		}
		if uc, err := di.Get[*mcpoauthstart.UseCase](r); err == nil {
			wd.StartMCPOAuth = uc
		}
		if uc, err := di.Get[*initializerepo.UseCase](r); err == nil {
			wd.InitializeRepo = uc
		}
		if uc, err := di.Get[*startoauth.UseCase](r); err == nil {
			wd.StartGitHubOAuth = uc
		}
		if uc, err := di.Get[*listinstallations.UseCase](r); err == nil {
			wd.ListGitHubInstallations = uc
		}
		if uc, err := di.Get[*listforinstallation.UseCase](r); err == nil {
			wd.ListGitHubRepos = uc
		}
		if uc, err := di.Get[*createlink.UseCase](r); err == nil {
			wd.LinkGitHubRepo = uc
		}
		if uc, err := di.Get[*listrepolinks.UseCase](r); err == nil {
			wd.ListProjectLinks = uc
		}
		return assistantwrites.NewService(wd), nil
	})
}

func registerChatUseCases(app *App, deps RegisterDeps) {
	AddScoped(app, func(r di.Resolver) (*createconversation.UseCase, error) {
		return createconversation.NewUseCase(di.MustGet[output.ChatRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*getconversation.UseCase, error) {
		return getconversation.NewUseCase(di.MustGet[output.ChatRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*listconversations.UseCase, error) {
		return listconversations.NewUseCase(di.MustGet[output.ChatRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*updateconversation.UseCase, error) {
		return updateconversation.NewUseCase(di.MustGet[output.ChatRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*archiveconversation.UseCase, error) {
		return archiveconversation.NewUseCase(di.MustGet[output.ChatRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*listchatmessages.UseCase, error) {
		return listchatmessages.NewUseCase(di.MustGet[output.ChatRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*getchatmessage.UseCase, error) {
		return getchatmessage.NewUseCase(di.MustGet[output.ChatRepository](r)), nil
	})

	AddScoped(app, func(r di.Resolver) (interfaces.AssistantPlanService, error) {
		return assistantplan.NewService(
			di.MustGet[*generatebacklog.UseCase](r),
			di.MustGet[*createbacklog.UseCase](r),
			deps.Logger,
		), nil
	})

	AddScoped(app, func(r di.Resolver) (*sendchatmessage.UseCase, error) {
		var (
			mcpProvider output.MCPProvider
			mcpServers  interfaces.MCPServersService
		)
		if deps.MCPEnabled {
			mcpProvider = deps.MCPProvider
			mcpServers = di.MustGet[interfaces.MCPServersService](r)
		}
		wallClock, lease, err := config.LiveChatBudgets()
		if err != nil {
			return nil, err
		}
		uc := sendchatmessage.NewUseCase(
			di.MustGet[output.ChatRepository](r),
			conversationHistory{deps.Conversations},
			newTrackedAgentLoop(agentloophatsu.Config{
				MaxIterations: deps.Chat.MaxIterations,
				MaxWallClock:  wallClock,
			}, deps.Logger, di.MustGet[output.LLMUsageRepository](r), deps.PricingCatalog, di.MustGet[interfaces.MonthlyLLMLimitService](r)),
			deps.LLMRegistry.StrictRoutingClient(),
			di.MustGet[interfaces.AssistantReadsService](r),
			di.MustGet[interfaces.AssistantWritesService](r),
			di.MustGet[interfaces.AssistantPlanService](r),
			deps.WebSearch,
			di.MustGet[interfaces.MessageAttachmentsService](r),
			di.MustGet[interfaces.TurngateService](r),
			sendchatmessage.Options{
				DefaultModel:     deps.Chat.DefaultModel,
				LeaseTimeout:     lease,
				MaxMessages:      deps.Chat.MaxHistoryMessages,
				MaxHistoryTokens: deps.Chat.MaxHistoryTokens,
			},
		).WithMCP(mcpProvider, mcpServers).WithEntitlements(di.MustGet[interfaces.EntitlementsService](r)).WithMonthlyLLMLimits(di.MustGet[interfaces.MonthlyLLMLimitService](r))
		// Platform memory is optional for chat composition; without it the
		// assistant retains today's prompt and tool surface.
		if help, err := di.Get[interfaces.AssistantHelpService](r); err == nil {
			uc.WithHelpTopics(help, deps.Logger)
		}
		uc.WithMemory(di.MustGet[interfaces.UserMemoryService](r), deps.Logger)
		uc.WithOrganizationMemory(di.MustGet[interfaces.AssistantMemoryService](r), deps.Logger)
		uc.WithStatus(di.MustGet[interfaces.AssistantStatusService](r))
		uc.WithModelPolicy(di.MustGet[interfaces.ModelPolicyService](r))
		return uc, nil
	})
}

func registerSessionUseCases(app *App, deps RegisterDeps) {
	sessionDirectives := func(r di.Resolver) func(context.Context, string, []string) (string, error) {
		prompts := di.MustGet[promptresolver.Service](r)
		return func(ctx context.Context, projectID string, repoLinkIDs []string) (string, error) {
			return prompts.ResolveDirectives(ctx, promptresolver.Input{
				ProjectID: projectID, RepoLinkIDs: repoLinkIDs, JobKind: sessionagent.SessionJobKind,
			})
		}
	}

	AddScoped(app, func(r di.Resolver) (interfaces.SessionAgentService, error) {
		var lifecycle interfaces.EnvironmentLifecycleService
		var appRetrier interface {
			RetryApp(context.Context, string) error
		}
		var envs output.EnvironmentRepository
		if uc, err := di.Get[interfaces.EnvironmentLifecycleService](r); err == nil {
			lifecycle = uc
		}
		if repo, err := di.Get[output.EnvironmentRepository](r); err == nil {
			envs = repo
		}
		if uc, err := di.Get[*rebootenvironment.UseCase](r); err == nil {
			appRetrier = uc
		}
		var writes interfaces.AssistantWritesService
		if w, err := di.Get[interfaces.AssistantWritesService](r); err == nil {
			writes = w
		}
		// The session agent edits repositories interactively, so it can be asked
		// to change the runtime — which lives only in the NAOKIFILE. Its build
		// hook is optional: without the image build usecase registered (API-only
		// process) the tool reports BUILD as unavailable instead of passing.
		var naokifileBuild nfworkspace.BuildFunc
		if uc, err := di.Get[*buildimage.UseCase](r); err == nil {
			naokifileBuild = uc.ToolBuildFunc(deps.Logger)
		}
		persistTimeout := time.Duration(deps.Sessions.PersistAgentTimeoutMins) * time.Minute
		if persistTimeout <= 0 {
			persistTimeout = 5 * time.Minute
		}
		usage := di.MustGet[output.LLMUsageRepository](r)
		persistAgent := persistagent.NewService(persistagent.Deps{
			LLM: deps.LLMRegistry.StrictRoutingClient(),
			Loop: newTrackedAgentLoop(agentloophatsu.Config{
				MaxIterations: 20,
				MaxWallClock:  persistTimeout,
			}, deps.Logger, usage, deps.PricingCatalog, di.MustGet[interfaces.MonthlyLLMLimitService](r)),
			// Optional PERSIST_AGENT_MODEL → turn model → SESSIONS DEFAULT_MODEL.
			Model:        deps.Sessions.PersistAgentModel,
			DefaultModel: deps.Sessions.DefaultModel,
			Timeout:      persistTimeout,
			Logger:       deps.Logger,
		})
		var (
			sessionMCPProvider output.MCPProvider
			sessionMCPServers  interfaces.MCPServersService
		)
		if deps.MCPEnabled {
			sessionMCPProvider = deps.MCPProvider
			sessionMCPServers = di.MustGet[interfaces.MCPServersService](r)
		}
		wallClock, _, err := config.LiveSessionsBudgets()
		if err != nil {
			return nil, err
		}
		return sessionagent.NewService(sessionagent.Deps{
			Writes:          writes,
			Lifecycle:       lifecycle,
			AppRetrier:      appRetrier,
			Supabase:        deps.SupabaseIntegrationService,
			Jobs:            deps.JobDispatch,
			Tickets:         di.MustGet[output.TicketRepository](r),
			Trackers:        di.MustGet[output.TicketTrackerRepository](r),
			Links:           di.MustGet[output.VCSRepositoryLinkRepository](r),
			Repositories:    deps.Platform.VCSRepository,
			Installations:   deps.Platform.VCSInstallation,
			VCS:             deps.VCSRegistry,
			Envs:            envs,
			RuntimeSettings: deps.Platform.OrgRuntimeSettings,
			Provider:        deps.Ecosystem,
			LLM:             deps.LLMRegistry.StrictRoutingClient(),
			Loop: newTrackedAgentLoop(agentloophatsu.Config{
				MaxIterations: deps.Sessions.MaxIterations,
				MaxWallClock:  wallClock,
			}, deps.Logger, usage, deps.PricingCatalog, di.MustGet[interfaces.MonthlyLLMLimitService](r)),
			NaokifileParser: deps.Parser,
			NaokifileBuild:  naokifileBuild,
			WebSearch:       deps.WebSearch,
			WebFetch:        deps.WebFetch,
			MCPProvider:     sessionMCPProvider,
			MCPServers:      sessionMCPServers,
			EnvTTL:          time.Duration(deps.Sessions.EnvTTLHours) * time.Hour,
			// BootWait must NOT track agent wall clock (that is hours). Zero →
			// sessionagent default 15m for environment readiness only.
			BootWait:          0,
			EnvironmentDomain: deps.EnvironmentDomain,
			PublicBaseURL:     deps.EnvironmentPublicBaseURL,
			PersistAgent:      persistAgent,
			UserMemory:        di.MustGet[interfaces.UserMemoryService](r),
			SessionMemory:     di.MustGet[interfaces.SessionMemoryService](r),
			Logger:            deps.Logger,
			// One cheap one-shot call after every turn, off the turn's path.
			StateKeeper: statekeeper.NewService(statekeeper.Deps{
				Completer: di.MustGet[interfaces.MeteredCompleter](r),
				LLM:       deps.LLMRegistry.StrictRoutingClient(),
				History:   conversationHistory{deps.Conversations},
				Tickets:   di.MustGet[output.TicketRepository](r),
				Model:     deps.Sessions.StateModel,
				Logger:    deps.Logger,
			}),
		}), nil
	})

	AddSingleton(app, func(di.Resolver) (interfaces.TurngateService, error) {
		return turngate.NewService(), nil
	})

	AddScoped(app, func(r di.Resolver) (*createsession.UseCase, error) {
		return createsession.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
			deps.Broadcast,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*getsession.UseCase, error) {
		return getsession.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listsessions.UseCase, error) {
		return listsessions.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*transitionsession.UseCase, error) {
		var lifecycle interfaces.EnvironmentLifecycleService
		var envs output.EnvironmentRepository
		if uc, err := di.Get[interfaces.EnvironmentLifecycleService](r); err == nil {
			lifecycle = uc
		}
		if repo, err := di.Get[output.EnvironmentRepository](r); err == nil {
			envs = repo
		}
		_, lease, err := config.LiveSessionsBudgets()
		if err != nil {
			return nil, err
		}
		return transitionsession.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
			envs,
			lifecycle,
			deps.Broadcast,
			lease,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*sendsessionmessage.UseCase, error) {
		var envs output.EnvironmentRepository
		if repo, err := di.Get[output.EnvironmentRepository](r); err == nil {
			envs = repo
		}
		_, lease, err := config.LiveSessionsBudgets()
		if err != nil {
			return nil, err
		}
		uc := sendsessionmessage.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			conversationHistory{deps.Conversations},
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			envs,
			di.MustGet[interfaces.SessionAgentService](r),
			deps.LLMRegistry.StrictRoutingClient(),
			di.MustGet[interfaces.TurngateService](r),
			sendsessionmessage.Options{
				DefaultModel:      deps.Sessions.DefaultModel,
				LeaseTimeout:      lease,
				MaxMessages:       deps.Sessions.MaxHistoryMessages,
				MaxHistoryTokens:  deps.Sessions.MaxHistoryTokens,
				EnvTTL:            time.Duration(deps.Sessions.EnvTTLHours) * time.Hour,
				EnvironmentDomain: deps.EnvironmentDomain,
				PublicBaseURL:     deps.EnvironmentPublicBaseURL,
			},
		).WithAttachments(di.MustGet[interfaces.MessageAttachmentsService](r)).WithEntitlements(di.MustGet[interfaces.EntitlementsService](r)).WithMonthlyLLMLimits(di.MustGet[interfaces.MonthlyLLMLimitService](r)).WithBroadcast(deps.Broadcast).
			WithDirectives(sessionDirectives(r)).
			WithMemory(di.MustGet[interfaces.UserMemoryService](r), di.MustGet[interfaces.SessionMemoryService](r), deps.Logger).WithModelPolicy(di.MustGet[interfaces.ModelPolicyService](r))
		if deps.Ecosystem != nil {
			uc.WithReferenceHints(deps.Ecosystem)
		}
		return uc, nil
	})
	AddScoped(app, func(r di.Resolver) (*answersessionmessage.UseCase, error) {
		var envs output.EnvironmentRepository
		if repo, err := di.Get[output.EnvironmentRepository](r); err == nil {
			envs = repo
		}
		_, lease, err := config.LiveSessionsBudgets()
		if err != nil {
			return nil, err
		}
		uc := answersessionmessage.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			conversationHistory{deps.Conversations},
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			envs,
			di.MustGet[interfaces.SessionAgentService](r),
			deps.LLMRegistry.StrictRoutingClient(),
			di.MustGet[interfaces.TurngateService](r),
			answersessionmessage.Options{
				DefaultModel:      deps.Sessions.DefaultModel,
				LeaseTimeout:      lease,
				MaxMessages:       deps.Sessions.MaxHistoryMessages,
				MaxHistoryTokens:  deps.Sessions.MaxHistoryTokens,
				EnvTTL:            time.Duration(deps.Sessions.EnvTTLHours) * time.Hour,
				EnvironmentDomain: deps.EnvironmentDomain,
				PublicBaseURL:     deps.EnvironmentPublicBaseURL,
			},
		).WithAttachments(di.MustGet[interfaces.MessageAttachmentsService](r)).WithBroadcast(deps.Broadcast).
			WithDirectives(sessionDirectives(r)).
			WithMemory(di.MustGet[interfaces.UserMemoryService](r), di.MustGet[interfaces.SessionMemoryService](r), deps.Logger).WithModelPolicy(di.MustGet[interfaces.ModelPolicyService](r))
		if deps.Ecosystem != nil {
			uc.WithReferenceHints(deps.Ecosystem)
		}
		return uc, nil
	})
	AddScoped(app, func(r di.Resolver) (*interruptsession.UseCase, error) {
		return interruptsession.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
			conversationHistory{deps.Conversations},
			di.MustGet[interfaces.TurngateService](r),
		), nil
	})
	// "Undo to here" puts the code back through the session's live workspace;
	// without an environment repository it rewinds the conversation only.
	AddScoped(app, func(r di.Resolver) (interfaces.SessionCodeRestoreService, error) {
		var envs output.EnvironmentRepository
		if repo, err := di.Get[output.EnvironmentRepository](r); err == nil {
			envs = repo
		}
		return sessionagent.NewCodeRestorer(sessionagent.RestoreDeps{
			Envs:         envs,
			Provider:     deps.Ecosystem,
			Repositories: deps.Platform.VCSRepository,
			VCS:          deps.VCSRegistry,
		}), nil
	})
	AddScoped(app, func(r di.Resolver) (*rewindsession.UseCase, error) {
		_, lease, err := config.LiveSessionsBudgets()
		if err != nil {
			return nil, err
		}
		return rewindsession.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
			deps.Conversations,
			di.MustGet[interfaces.SessionCodeRestoreService](r),
			rewindsession.Options{LeaseTimeout: lease, MaxMessages: deps.Sessions.MaxHistoryMessages},
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*forksession.UseCase, error) {
		_, lease, err := config.LiveSessionsBudgets()
		if err != nil {
			return nil, err
		}
		return forksession.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
			deps.Conversations,
			di.MustGet[*rewindsession.UseCase](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			deps.Platform.VCSInstallation,
			deps.VCSRegistry,
			deps.Broadcast,
			forksession.Options{LeaseTimeout: lease},
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*versionmarks.UseCase, error) {
		return versionmarks.NewUseCase(di.MustGet[*rewindsession.UseCase](r), deps.Conversations), nil
	})
	AddScoped(app, func(r di.Resolver) (*enqueuesession.UseCase, error) {
		return enqueuesession.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
			deps.Sessions.DefaultModel,
		).WithAttachments(di.MustGet[interfaces.MessageAttachmentsService](r)).WithEntitlements(di.MustGet[interfaces.EntitlementsService](r)).WithBroadcast(deps.Broadcast).WithModelPolicy(di.MustGet[interfaces.ModelPolicyService](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*pressuresession.UseCase, error) {
		return pressuresession.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listsessioninbounds.UseCase, error) {
		return listsessioninbounds.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*updatesessioninbound.UseCase, error) {
		return updatesessioninbound.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
		).WithAttachments(di.MustGet[interfaces.MessageAttachmentsService](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*deletesessioninbound.UseCase, error) {
		return deletesessioninbound.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
		), nil
	})
}

func registerAgenticUseCases(app *App, deps RegisterDeps) {
	AddScoped(app, func(r di.Resolver) (interfaces.AgenticAgentService, error) {
		var dispatch interfaces.JobDispatchService
		if deps.JobsEnabled {
			dispatch = deps.JobDispatch
		}
		var (
			agenticMCPProvider output.MCPProvider
			agenticMCPServers  interfaces.MCPServersService
		)
		if deps.MCPEnabled {
			agenticMCPProvider = deps.MCPProvider
			agenticMCPServers = di.MustGet[interfaces.MCPServersService](r)
		}
		// Read-only: agentic inspects an environment a session or an execution
		// job already booted, and never provisions one of its own.
		var agenticEnvs output.EnvironmentRepository
		if deps.Ecosystem != nil {
			agenticEnvs = di.MustGet[output.EnvironmentRepository](r)
		}
		wallClock, _, err := config.LiveAgenticBudgets()
		if err != nil {
			return nil, err
		}
		return agenticagent.NewService(agenticagent.Deps{
			Reads:       di.MustGet[interfaces.AssistantReadsService](r),
			Writes:      di.MustGet[interfaces.AssistantWritesService](r),
			Tickets:     di.MustGet[output.TicketRepository](r),
			Trackers:    di.MustGet[output.TicketTrackerRepository](r),
			Dispatch:    dispatch,
			LLM:         deps.LLMRegistry.StrictRoutingClient(),
			WebSearch:   deps.WebSearch,
			WebFetch:    deps.WebFetch,
			MCPProvider: agenticMCPProvider,
			MCPServers:  agenticMCPServers,
			Envs:        agenticEnvs,
			Provider:    deps.Ecosystem,
			Loop: newTrackedAgentLoop(agentloophatsu.Config{
				MaxIterations: deps.Agentic.MaxIterations,
				MaxWallClock:  wallClock,
			}, deps.Logger, di.MustGet[output.LLMUsageRepository](r), deps.PricingCatalog, di.MustGet[interfaces.MonthlyLLMLimitService](r)),
		}), nil
	})

	AddScoped(app, func(r di.Resolver) (*sendagenticmessage.UseCase, error) {
		prompts := di.MustGet[promptresolver.Service](r)
		resolveSystem := func(ctx context.Context, agentID, projectID string, repoLinkIDs []string, tk *ticket.Ticket) (string, error) {
			return prompts.ResolveSystem(ctx, promptresolver.Input{
				AgentID:     agentID,
				ProjectID:   projectID,
				RepoLinkIDs: repoLinkIDs,
				JobKind:     agenticprompt.JobKind,
				Ticket:      tk,
			})
		}
		_, lease, err := config.LiveAgenticBudgets()
		if err != nil {
			return nil, err
		}
		uc := sendagenticmessage.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			conversationHistory{deps.Conversations},
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			di.MustGet[output.OrgAgentRepository](r),
			resolveSystem,
			di.MustGet[interfaces.AgenticAgentService](r),
			di.MustGet[output.AgenticThreadLeaseRepository](r),
			deps.Broadcast,
			deps.LLMRegistry.StrictRoutingClient(),
			deps.Logger,
			di.MustGet[interfaces.TurngateService](r),
			sendagenticmessage.Options{
				DefaultModel:     deps.Agentic.DefaultModel,
				MaxMessages:      deps.Agentic.MaxHistoryMessages,
				MaxHistoryTokens: deps.Agentic.MaxHistoryTokens,
				LeaseTimeout:     lease,
			},
		).WithAttachments(di.MustGet[interfaces.MessageAttachmentsService](r)).WithEntitlements(di.MustGet[interfaces.EntitlementsService](r)).WithMonthlyLLMLimits(di.MustGet[interfaces.MonthlyLLMLimitService](r)).WithModelPolicy(di.MustGet[interfaces.ModelPolicyService](r))
		if deps.Ecosystem != nil {
			uc.WithReferenceHints(deps.Ecosystem, di.MustGet[output.EnvironmentRepository](r))
		}
		return uc, nil
	})
	AddScoped(app, func(r di.Resolver) (*answeragenticmessage.UseCase, error) {
		prompts := di.MustGet[promptresolver.Service](r)
		resolveSystem := func(ctx context.Context, agentID, projectID string, repoLinkIDs []string, tk *ticket.Ticket) (string, error) {
			return prompts.ResolveSystem(ctx, promptresolver.Input{
				AgentID:     agentID,
				ProjectID:   projectID,
				RepoLinkIDs: repoLinkIDs,
				JobKind:     agenticprompt.JobKind,
				Ticket:      tk,
			})
		}
		_, lease, err := config.LiveAgenticBudgets()
		if err != nil {
			return nil, err
		}
		uc := answeragenticmessage.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			conversationHistory{deps.Conversations},
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			di.MustGet[output.OrgAgentRepository](r),
			resolveSystem,
			di.MustGet[interfaces.AgenticAgentService](r),
			di.MustGet[output.AgenticThreadLeaseRepository](r),
			deps.Broadcast,
			deps.LLMRegistry.StrictRoutingClient(),
			deps.Logger,
			di.MustGet[interfaces.TurngateService](r),
			answeragenticmessage.Options{
				DefaultModel:     deps.Agentic.DefaultModel,
				MaxMessages:      deps.Agentic.MaxHistoryMessages,
				MaxHistoryTokens: deps.Agentic.MaxHistoryTokens,
				LeaseTimeout:     lease,
			},
		).WithAttachments(di.MustGet[interfaces.MessageAttachmentsService](r)).WithModelPolicy(di.MustGet[interfaces.ModelPolicyService](r))
		if deps.Ecosystem != nil {
			uc.WithReferenceHints(deps.Ecosystem, di.MustGet[output.EnvironmentRepository](r))
		}
		return uc, nil
	})
}
