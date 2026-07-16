package composition

import (
	"fmt"
	"time"

	yamlparser "naokiagents/service/adapters/naokifileparser/yaml"
	"naokiagents/service/adapters/permissionenforcer"
	chatrepo "naokiagents/service/adapters/repositories/chatrepository/postgresql"
	sessionstaterepo "naokiagents/service/adapters/repositories/sessionstaterepository/postgresql"
	inviterepo "naokiagents/service/adapters/repositories/invitetokenrepository/postgresql"
	mcpconnectionstore "naokiagents/service/adapters/repositories/mcpconnectionstore/postgresql"
	mcpserverrepo "naokiagents/service/adapters/repositories/mcpserverrepository/postgresql"
	orgagentrepo "naokiagents/service/adapters/repositories/orgagentrepository/postgresql"
	orgdirectiverepo "naokiagents/service/adapters/repositories/orgdirectiverepository/postgresql"
	orgskillrepo "naokiagents/service/adapters/repositories/orgskillrepository/postgresql"
	projectvarsrepo "naokiagents/service/adapters/repositories/projectvariables/postgresql"
	ticketoverlaysrepo "naokiagents/service/adapters/repositories/ticketvariableoverlays/postgresql"
	projectmemberrepo "naokiagents/service/adapters/repositories/projectmemberrepository/postgresql"
	projectrepo "naokiagents/service/adapters/repositories/projectrepository/postgresql"
	ticketagentrepo "naokiagents/service/adapters/repositories/ticketagentrepository/postgresql"
	tkteventrepo "naokiagents/service/adapters/repositories/ticketeventrepository/postgresql"
	ticketmemberrepo "naokiagents/service/adapters/repositories/ticketmemberrepository/postgresql"
	ticketrepo "naokiagents/service/adapters/repositories/ticketrepository/postgresql"
	trackerrepo "naokiagents/service/adapters/repositories/tickettrackerrepository/postgresql"
	linkrepo "naokiagents/service/adapters/repositories/vcsrepositorylinkrepository/postgresql"
	"naokiagents/service/core/application/interfaces"
	agentloophatsu "naokiagents/service/core/application/services/agentloop/engines/hatsu"
	assistantplan "naokiagents/service/core/application/services/chat/assistantplan"
	assistantreads "naokiagents/service/core/application/services/chat/assistantreads"
	assistantwrites "naokiagents/service/core/application/services/chat/assistantwrites"
	currentorganization "naokiagents/service/core/application/services/currentorganization"
	"naokiagents/service/core/application/services/dependencyanalyzer"
	mcpserverssvc "naokiagents/service/core/application/services/mcp/servers"
	organizationinvitesvc "naokiagents/service/core/application/services/organizationinvite"
	declaredreqs "naokiagents/service/core/application/services/projects"
	"naokiagents/service/core/application/services/promptresolver"
	objectstorage "naokiagents/service/core/application/services/storage/objectstorage"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	sessionagent "naokiagents/service/core/application/services/sessionagent"
	ticketeventappendsvc "naokiagents/service/core/application/services/tickets/ticketeventappend"
	sendchatmessage "naokiagents/service/core/application/usecases/chat/capabilities/messages/send"
	sendsessionmessage "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/send"
	transitionsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/transition"
	createsession "naokiagents/service/core/application/usecases/tickets/resources/sessions/create"
	getsession "naokiagents/service/core/application/usecases/tickets/resources/sessions/get"
	listsessions "naokiagents/service/core/application/usecases/tickets/resources/sessions/list"
	archiveconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/archive"
	createconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/create"
	getconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/get"
	listconversations "naokiagents/service/core/application/usecases/chat/resources/conversations/list"
	updateconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/update"
	getchatmessage "naokiagents/service/core/application/usecases/chat/resources/messages/get"
	listchatmessages "naokiagents/service/core/application/usecases/chat/resources/messages/list"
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
	varsdelete "naokiagents/service/core/application/usecases/projects/resources/variables/delete"
	varslist "naokiagents/service/core/application/usecases/projects/resources/variables/list"
	varsupsert "naokiagents/service/core/application/usecases/projects/resources/variables/upsert"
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
	getboard "naokiagents/service/core/application/usecases/tickets/capabilities/board/get"
	setrunmode "naokiagents/service/core/application/usecases/tickets/capabilities/runtimevars/setrunmode"
	setvaluetarget "naokiagents/service/core/application/usecases/tickets/capabilities/runtimevars/setvaluetarget"
	overlaysdelete "naokiagents/service/core/application/usecases/tickets/resources/variableoverlays/delete"
	overlayslist "naokiagents/service/core/application/usecases/tickets/resources/variableoverlays/list"
	overlaysupsert "naokiagents/service/core/application/usecases/tickets/resources/variableoverlays/upsert"
	publishticket "naokiagents/service/core/application/usecases/tickets/capabilities/publishticket"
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
	createthread "naokiagents/service/core/application/usecases/tickets/resources/threads/create"
	listthreads "naokiagents/service/core/application/usecases/tickets/resources/threads/list"
	createticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/create"
	deleteticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/delete"
	getticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/get"
	listtickets "naokiagents/service/core/application/usecases/tickets/resources/tickets/list"
	updateticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/update"
	deletetracker "naokiagents/service/core/application/usecases/tickets/resources/trackers/delete"
	gettracker "naokiagents/service/core/application/usecases/tickets/resources/trackers/get"
	listtrackers "naokiagents/service/core/application/usecases/tickets/resources/trackers/list"
	startoauth "naokiagents/service/core/application/usecases/vcs/capabilities/oauth/start"
	listinstallations "naokiagents/service/core/application/usecases/vcs/resources/installations/list"
	createlink "naokiagents/service/core/application/usecases/vcs/resources/links/create"
	listrepolinks "naokiagents/service/core/application/usecases/vcs/resources/links/list"
	initializerepo "naokiagents/service/core/application/usecases/vcs/resources/repositories/initialize"
	listforinstallation "naokiagents/service/core/application/usecases/vcs/resources/repositories/listforinstallation"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
	"naokiagents/service/infrastructure/postgresql"
	"naokiagents/service/presentation/service/internal/bootstrap/llmregistry"
)

// PlatformRepos holds platform-scoped singleton repositories shared across org scopes.
type PlatformRepos struct {
	Account         output.AccountRepository
	Organization    output.OrganizationRepository
	OrgRole         output.OrgRoleRepository
	ProjectRole     output.ProjectRoleRepository
	OrgSubStatus    output.OrgSubStatusRepository
	Naokifile       output.NaokifileRepository
	VCSInstallation output.VCSInstallationRepository
	VCSRepository   output.VCSRepositoryRepository
	RepoImageBuild  output.RepoImageBuildRepository
	Template        output.TemplateRepository
	JobQueue        output.JobQueue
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
	Enabled                    bool
	MaxIterations              int
	MaxMinutesTimeout          int
	MaxMinutesLease            int
	DefaultModel               string
	MaxHistoryMessages         int
	MaxHistoryTokens           int
	EnvTTLHours                int
	WorklogSnapshotEveryNTurns int
}

// RegisterDeps holds bootstrap dependencies needed to register the org-scoped graph.
type RegisterDeps struct {
	PG          *postgresql.Client
	TxMgr       output.TxManager
	Logger      output.Logger
	Broadcast   interfaces.BroadcastService
	JobDispatch interfaces.JobDispatchService

	Platform PlatformRepos

	// Object storage (nil ObjectStorage disables the org-scoped image use cases).
	// The pointer accessors are plain DB reads with no storage dependency, so
	// they are always supplied and let list/detail reads embed signed URLs (D-27)
	// only when ObjectStorage is present.
	ObjectStorage        interfaces.ObjectStorageService
	BucketRepo           output.BucketRepository
	OrgLogoPointer       output.OrganizationLogoPointer
	AccountAvatarPointer output.AccountAvatarPointer

	LLMRegistry *llmregistry.Registry
	Parser      yamlparser.Parser

	JobsEnabled bool

	ProjectSecretKey   string
	ProjectSecretKeyID string

	Chat     ChatConfig
	Sessions SessionsConfig

	InviteEmailDispatch            bool
	OrganizationInvitationCallback string
	SMTPOutboundFrom               string

	VCSRegistry output.VCSProviderRegistry
	WebSearch   output.WebSearchProvider

	// MCPProvider is nil when the MCP kill-switch is off; MCPEnabled gates
	// injection of the meta-tools into the ticket agent loops.
	MCPProvider output.MCPProvider
	MCPEnabled  bool

	// MCP OAuth (PR 3). Client/Signer are nil when no OAuth state secret is
	// configured; the CRUD/tool pipeline works without them.
	MCPOAuthClient      output.MCPOAuthClient
	MCPOAuthSigner      output.MCPOAuthStateSigner
	MCPOAuthRedirectURI string

	EnvironmentsProvider     output.EnvironmentsProvider
	EnvironmentDomain        string
	EnvironmentPublicBaseURL string
	EnvironmentTTL           time.Duration
}

// RegisterAll registers org-scoped repositories, services, and org-scoped use cases.
func RegisterAll(app *App, deps RegisterDeps) error {
	c := app.Container()

	di.Register(c, di.Scoped, func(*di.Scope) input.ScopeContext {
		return currentorganization.NewScopeContext()
	})
	di.Register(c, di.Scoped, func(s *di.Scope) input.CurrentOrganization {
		return currentorganization.FromScopeContext(di.Resolve[input.ScopeContext](s))
	})

	org := func(s *di.Scope) input.CurrentOrganization {
		return di.Resolve[input.CurrentOrganization](s)
	}

	di.Register(c, di.Scoped, func(s *di.Scope) output.OrgAgentRepository {
		return orgagentrepo.NewRepository(deps.PG, org(s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) output.OrgSkillRepository {
		return orgskillrepo.NewRepository(deps.PG, org(s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) output.OrgDirectiveRepository {
		return orgdirectiverepo.NewRepository(deps.PG, org(s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) output.TicketAgentRepository {
		return ticketagentrepo.NewRepository(deps.PG, org(s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) output.TicketMemberRepository {
		return ticketmemberrepo.NewRepository(deps.PG, org(s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) output.ProjectMemberRepository {
		return projectmemberrepo.NewRepository(deps.PG, org(s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) output.ProjectRepository {
		return projectrepo.NewRepository(deps.PG, org(s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) output.TicketTrackerRepository {
		return trackerrepo.NewRepository(deps.PG, org(s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) output.TicketRepository {
		return ticketrepo.NewRepository(deps.PG, org(s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) output.TicketEventRepository {
		return tkteventrepo.NewRepository(deps.PG, org(s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) output.VariableRepository {
		v, err := projectvarsrepo.New(deps.PG, org(s), deps.ProjectSecretKey, deps.ProjectSecretKeyID)
		if err != nil {
			panic(fmt.Sprintf("init project variables: %v", err))
		}
		return v
	})
	di.Register(c, di.Scoped, func(s *di.Scope) output.TicketVariableOverlayRepository {
		o, err := ticketoverlaysrepo.New(deps.PG, org(s), deps.ProjectSecretKey, deps.ProjectSecretKeyID)
		if err != nil {
			panic(fmt.Sprintf("init ticket variable overlays: %v", err))
		}
		return o
	})
	di.Register(c, di.Scoped, func(s *di.Scope) output.MCPServerRepository {
		// ProjectSecretKey is the pgcrypto key for the encrypted header
		// column (org-scoped, same mechanism as the OAuth tokens).
		return mcpserverrepo.NewRepository(deps.PG, org(s), deps.ProjectSecretKey)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) output.MCPConnectionStore {
		// ProjectSecretKey doubles as the pgcrypto key for OAuth tokens
		// (same interim mechanism as the vault); empty → discovery-only.
		return mcpconnectionstore.NewStore(deps.PG, org(s), deps.ProjectSecretKey)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) interfaces.MCPServersService {
		svc := mcpserverssvc.New(
			di.Resolve[output.MCPServerRepository](s),
			di.Resolve[output.MCPConnectionStore](s),
		)
		if deps.MCPOAuthClient != nil {
			svc = svc.WithOAuth(deps.MCPOAuthClient)
		}
		return svc
	})
	di.Register(c, di.Scoped, func(s *di.Scope) output.ChatRepository {
		return chatrepo.NewRepository(deps.PG, org(s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) output.SessionStateRepository {
		return sessionstaterepo.NewRepository(deps.PG, org(s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) output.InviteTokenRepository {
		return inviterepo.NewRepository(deps.PG, org(s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) output.VCSRepositoryLinkRepository {
		return linkrepo.NewRepository(deps.PG, org(s))
	})


	di.Register(c, di.Scoped, func(s *di.Scope) output.PermissionEnforcer {
		return permissionenforcer.New(
			deps.Platform.Organization,
			deps.Platform.OrgRole,
			di.Resolve[output.ProjectRepository](s),
			di.Resolve[output.ProjectMemberRepository](s),
			deps.Platform.ProjectRole,
		)
	})

	di.Register(c, di.Scoped, func(s *di.Scope) promptresolver.Service {
		return promptresolver.NewService(
			di.Resolve[output.OrgAgentRepository](s),
			di.Resolve[output.OrgSkillRepository](s),
			di.Resolve[output.OrgDirectiveRepository](s),
		)
	})

	di.Register(c, di.Scoped, func(s *di.Scope) interfaces.TicketEventAppendService {
		return ticketeventappendsvc.NewService(di.Resolve[output.TicketEventRepository](s), deps.Broadcast)
	})

	di.Register(c, di.Scoped, func(s *di.Scope) organizationinvitesvc.Service {
		return organizationinvitesvc.NewService(di.Resolve[output.InviteTokenRepository](s))
	})

	di.Register(c, di.Scoped, func(s *di.Scope) *ticketMoveBundle {
		tickets := di.Resolve[output.TicketRepository](s)
		trackers := di.Resolve[output.TicketTrackerRepository](s)
		eventAppend := di.Resolve[interfaces.TicketEventAppendService](s)
		var evalEnq *ticketmove.EvalEnqueuer
		if deps.JobsEnabled {
			evalEnq = ticketmove.NewEvalEnqueuer(
				tickets,
				di.Resolve[output.TicketAgentRepository](s),
				trackers,
				di.Resolve[output.VCSRepositoryLinkRepository](s),
				deps.JobDispatch,
			)
		}
		base := ticketmove.NewTicketMoveService(
			trackers, tickets, deps.TxMgr, evalEnq,
			deps.Platform.OrgSubStatus, deps.JobDispatch, deps.Broadcast,
		)
		var analyzer dependencyanalyzer.Service
		if deps.JobsEnabled {
			analyzer = dependencyanalyzer.New(dependencyanalyzer.Deps{
				Tickets:       tickets,
				Trackers:      trackers,
				Links:         di.Resolve[output.VCSRepositoryLinkRepository](s),
				Installations: deps.Platform.VCSInstallation,
				VCS:           deps.VCSRegistry,
				Events:        di.Resolve[output.TicketEventRepository](s),
				TicketMove:    base,
				EventAppend:   eventAppend,
				Logger:        deps.Logger,
			})
			base = ticketmove.WithInProgressGuard(base, analyzer)
		}
		return &ticketMoveBundle{Move: base, Analyzer: analyzer}
	})
	di.Register(c, di.Scoped, func(s *di.Scope) ticketmove.TicketMoveService {
		return di.Resolve[*ticketMoveBundle](s).Move
	})
	di.Register(c, di.Scoped, func(s *di.Scope) dependencyanalyzer.Service {
		return di.Resolve[*ticketMoveBundle](s).Analyzer
	})

	di.Register(c, di.Scoped, func(s *di.Scope) declaredreqs.Service {
		return declaredreqs.NewService(
			di.Resolve[output.ProjectRepository](s),
			di.Resolve[output.VCSRepositoryLinkRepository](s),
			deps.Platform.Naokifile,
			deps.Parser,
			di.Resolve[output.VariableRepository](s),
			deps.VCSRegistry,
		)
	})

	if deps.Chat.Enabled || deps.Sessions.Enabled {
		di.Register(c, di.Scoped, func(s *di.Scope) interfaces.AssistantReadsService {
			return assistantreads.NewService(
				di.Resolve[output.TicketRepository](s),
				di.Resolve[output.TicketTrackerRepository](s),
				di.Resolve[output.ProjectRepository](s),
				di.Resolve[output.TicketEventRepository](s),
				deps.Logger,
			)
		})
	}

	registerOrgInviteUseCases(c, deps)
	registerCatalogUseCases(c, deps)
	registerProjectUseCases(c, deps)
	registerTicketUseCases(c, deps)
	registerEnvironmentUseCases(c, deps, org)
	if deps.Chat.Enabled {
		registerChatUseCases(c, deps)
	}
	if deps.Sessions.Enabled {
		registerSessionUseCases(c, deps)
	}
	if deps.ObjectStorage != nil {
		registerStorageUseCases(c, deps)
	}

	return nil
}

// registerStorageUseCases registers the org-scoped image use cases (org logo,
// agent avatar). Account avatars are auth tier and wired as singletons in
// WireInfra. Only called when object storage is enabled.
func registerStorageUseCases(c *di.Container, deps RegisterDeps) {
	// output.AgentAvatarPointer is registered in registerCatalogUseCases (always),
	// so the agents list can embed signed URLs whether or not storage is enabled.
	di.Register(c, di.Scoped, func(s *di.Scope) *setlogo.UseCase {
		return setlogo.NewUseCase(deps.ObjectStorage, deps.BucketRepo, deps.OrgLogoPointer, di.Resolve[input.CurrentOrganization](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *getlogo.UseCase {
		return getlogo.NewUseCase(deps.ObjectStorage, deps.OrgLogoPointer, di.Resolve[input.CurrentOrganization](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *removelogo.UseCase {
		return removelogo.NewUseCase(deps.ObjectStorage, deps.OrgLogoPointer, di.Resolve[input.CurrentOrganization](s))
	})

	di.Register(c, di.Scoped, func(s *di.Scope) *setagentavatar.UseCase {
		return setagentavatar.NewUseCase(deps.ObjectStorage, deps.BucketRepo, di.Resolve[output.OrgAgentRepository](s), di.Resolve[output.AgentAvatarPointer](s), di.Resolve[input.CurrentOrganization](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *getagentavatar.UseCase {
		return getagentavatar.NewUseCase(deps.ObjectStorage, di.Resolve[output.AgentAvatarPointer](s), di.Resolve[input.CurrentOrganization](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *removeagentavatar.UseCase {
		return removeagentavatar.NewUseCase(deps.ObjectStorage, di.Resolve[output.AgentAvatarPointer](s), di.Resolve[input.CurrentOrganization](s))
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

func registerOrgInviteUseCases(c *di.Container, deps RegisterDeps) {
	di.Register(c, di.Scoped, func(s *di.Scope) *getorganization.UseCase {
		return getorganization.NewUseCase(
			deps.Platform.Organization,
			deps.OrgLogoPointer,
			imagesOrNoop(deps.ObjectStorage),
			di.Resolve[input.CurrentOrganization](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *updateorganization.UseCase {
		return updateorganization.NewUseCase(deps.Platform.Organization, di.Resolve[input.CurrentOrganization](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *deleteorganization.UseCase {
		return deleteorganization.NewUseCase(deps.Platform.Organization, di.Resolve[input.CurrentOrganization](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *listorganizationmembers.UseCase {
		return listorganizationmembers.NewUseCase(
			deps.Platform.Organization,
			deps.Platform.Account,
			deps.AccountAvatarPointer,
			imagesOrNoop(deps.ObjectStorage),
			di.Resolve[input.CurrentOrganization](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *updateorganizationmember.UseCase {
		return updateorganizationmember.NewUseCase(deps.Platform.Organization, di.Resolve[input.CurrentOrganization](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *listinvites.UseCase {
		return listinvites.NewUseCase(di.Resolve[output.InviteTokenRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *createinvite.UseCase {
		var inviteDispatch interfaces.JobDispatchService
		if deps.InviteEmailDispatch {
			inviteDispatch = deps.JobDispatch
		}
		return createinvite.NewUseCase(
			deps.Platform.OrgRole,
			di.Resolve[output.InviteTokenRepository](s),
			inviteDispatch,
			deps.TxMgr,
			deps.OrganizationInvitationCallback,
			deps.SMTPOutboundFrom,
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *previewinvite.UseCase {
		return previewinvite.NewUseCase(
			di.Resolve[organizationinvitesvc.Service](s),
			deps.Platform.Organization,
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *cancelinvite.UseCase {
		return cancelinvite.NewUseCase(di.Resolve[output.InviteTokenRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *acceptinvite.UseCase {
		return acceptinvite.NewUseCase(
			deps.Platform.Organization,
			di.Resolve[organizationinvitesvc.Service](s),
			di.Resolve[output.InviteTokenRepository](s),
			deps.TxMgr,
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *removeorganizationmember.UseCase {
		return removeorganizationmember.NewUseCase(
			deps.Platform.Organization,
			di.Resolve[output.ProjectMemberRepository](s),
			deps.TxMgr,
			di.Resolve[input.CurrentOrganization](s),
		)
	})
}

func registerCatalogUseCases(c *di.Container, deps RegisterDeps) {
	// The agent avatar pointer is a plain DB accessor (org_agents.avatar_object_id)
	// with no storage dependency, so it is registered here (always) rather than in
	// the storage-gated block: the agents list embeds signed avatar URLs (D-27)
	// only when ObjectStorage is present, but must resolve the pointer regardless.
	di.Register(c, di.Scoped, func(s *di.Scope) output.AgentAvatarPointer {
		return orgagentrepo.NewRepository(deps.PG, di.Resolve[input.CurrentOrganization](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *listagents.UseCase {
		return listagents.NewUseCase(
			di.Resolve[output.OrgAgentRepository](s),
			di.Resolve[output.AgentAvatarPointer](s),
			imagesOrNoop(deps.ObjectStorage),
			di.Resolve[input.CurrentOrganization](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *getagent.UseCase {
		return getagent.NewUseCase(di.Resolve[output.OrgAgentRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *createagent.UseCase {
		return createagent.NewUseCase(di.Resolve[output.OrgAgentRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *updateagent.UseCase {
		return updateagent.NewUseCase(di.Resolve[output.OrgAgentRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *deleteagent.UseCase {
		return deleteagent.NewUseCase(di.Resolve[output.OrgAgentRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *linkagentskill.UseCase {
		return linkagentskill.NewUseCase(
			di.Resolve[output.OrgAgentRepository](s),
			di.Resolve[output.OrgSkillRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *unlinkagentskill.UseCase {
		return unlinkagentskill.NewUseCase(di.Resolve[output.OrgAgentRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *listskills.UseCase {
		return listskills.NewUseCase(di.Resolve[output.OrgSkillRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *getskill.UseCase {
		return getskill.NewUseCase(di.Resolve[output.OrgSkillRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *createskill.UseCase {
		return createskill.NewUseCase(di.Resolve[output.OrgSkillRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *updateskill.UseCase {
		return updateskill.NewUseCase(di.Resolve[output.OrgSkillRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *deleteskill.UseCase {
		return deleteskill.NewUseCase(di.Resolve[output.OrgSkillRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *listorgdirectives.UseCase {
		return listorgdirectives.NewUseCase(di.Resolve[output.OrgDirectiveRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *getdirective.UseCase {
		return getdirective.NewUseCase(di.Resolve[output.OrgDirectiveRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *createdirective.UseCase {
		return createdirective.NewUseCase(di.Resolve[output.OrgDirectiveRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *updatedirective.UseCase {
		return updatedirective.NewUseCase(di.Resolve[output.OrgDirectiveRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *deletedirective.UseCase {
		return deletedirective.NewUseCase(di.Resolve[output.OrgDirectiveRepository](s))
	})
}

func registerProjectUseCases(c *di.Container, deps RegisterDeps) {
	di.Register(c, di.Scoped, func(s *di.Scope) *listprojectmembers.UseCase {
		return listprojectmembers.NewUseCase(di.Resolve[output.ProjectMemberRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *addprojectmember.UseCase {
		return addprojectmember.NewUseCase(
			di.Resolve[output.ProjectMemberRepository](s),
			deps.Platform.ProjectRole,
			deps.Platform.Organization,
			di.Resolve[output.ProjectRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *updateprojectmember.UseCase {
		return updateprojectmember.NewUseCase(
			di.Resolve[output.ProjectMemberRepository](s),
			deps.Platform.ProjectRole,
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *removeprojectmember.UseCase {
		return removeprojectmember.NewUseCase(di.Resolve[output.ProjectMemberRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *listprojectroles.UseCase {
		return listprojectroles.NewUseCase(deps.Platform.ProjectRole)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *createproject.UseCase {
		return createproject.NewUseCase(
			di.Resolve[output.ProjectRepository](s),
			di.Resolve[output.TicketTrackerRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *listprojects.UseCase {
		return listprojects.NewUseCase(di.Resolve[output.ProjectRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *getproject.UseCase {
		return getproject.NewUseCase(di.Resolve[output.ProjectRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *updateproject.UseCase {
		return updateproject.NewUseCase(di.Resolve[output.ProjectRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *deleteproject.UseCase {
		return deleteproject.NewUseCase(di.Resolve[output.ProjectRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *listactivejobs.UseCase {
		return listactivejobs.NewUseCase(deps.Platform.JobQueue)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *varslist.UseCase {
		return varslist.NewUseCase(
			di.Resolve[output.ProjectRepository](s),
			di.Resolve[output.VCSRepositoryLinkRepository](s),
			di.Resolve[output.VariableRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *varsupsert.UseCase {
		return varsupsert.NewUseCase(
			di.Resolve[output.ProjectRepository](s),
			di.Resolve[output.VCSRepositoryLinkRepository](s),
			di.Resolve[output.VariableRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *varsdelete.UseCase {
		return varsdelete.NewUseCase(
			di.Resolve[output.ProjectRepository](s),
			di.Resolve[output.VCSRepositoryLinkRepository](s),
			di.Resolve[output.VariableRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *mcplist.UseCase {
		return mcplist.NewUseCase(
			di.Resolve[output.MCPServerRepository](s),
			di.Resolve[output.MCPConnectionStore](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *mcpinspect.UseCase {
		// Provider may be nil when the kill-switch is off; the use case
		// reports "unreachable" rather than dialing.
		return mcpinspect.NewUseCase(
			di.Resolve[output.ProjectRepository](s),
			di.Resolve[interfaces.MCPServersService](s),
			deps.MCPProvider,
		)
	})
	if deps.MCPOAuthClient != nil && deps.MCPOAuthSigner != nil {
		di.Register(c, di.Scoped, func(s *di.Scope) *mcpoauthstart.UseCase {
			return mcpoauthstart.NewUseCase(
				di.Resolve[output.ProjectRepository](s),
				di.Resolve[output.MCPServerRepository](s),
				deps.MCPOAuthClient,
				di.Resolve[output.MCPConnectionStore](s),
				deps.MCPOAuthSigner,
				deps.MCPOAuthRedirectURI,
			)
		})
		di.Register(c, di.Scoped, func(s *di.Scope) *mcpoauthcomplete.UseCase {
			return mcpoauthcomplete.NewUseCase(
				di.Resolve[output.ProjectRepository](s),
				di.Resolve[output.MCPServerRepository](s),
				deps.MCPOAuthClient,
				di.Resolve[output.MCPConnectionStore](s),
				deps.MCPOAuthSigner,
				deps.MCPOAuthRedirectURI,
			)
		})
	}
	di.Register(c, di.Scoped, func(s *di.Scope) *mcpupsert.UseCase {
		return mcpupsert.NewUseCase(di.Resolve[output.MCPServerRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *mcpdelete.UseCase {
		return mcpdelete.NewUseCase(di.Resolve[output.MCPServerRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *mcplink.UseCase {
		return mcplink.NewUseCase(
			di.Resolve[output.ProjectRepository](s),
			di.Resolve[output.MCPServerRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *mcpunlink.UseCase {
		return mcpunlink.NewUseCase(
			di.Resolve[output.ProjectRepository](s),
			di.Resolve[output.MCPServerRepository](s),
		)
	})
}

func registerTicketUseCases(c *di.Container, deps RegisterDeps) {
	di.Register(c, di.Scoped, func(s *di.Scope) *listtrackers.UseCase {
		return listtrackers.NewUseCase(
			di.Resolve[output.ProjectRepository](s),
			di.Resolve[output.TicketTrackerRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *gettracker.UseCase {
		return gettracker.NewUseCase(di.Resolve[output.TicketTrackerRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *deletetracker.UseCase {
		return deletetracker.NewUseCase(di.Resolve[output.TicketTrackerRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *createticket.UseCase {
		return createticket.NewUseCase(
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketAgentRepository](s),
			deps.Broadcast,
			di.Resolve[output.TicketMemberRepository](s),
			di.Resolve[output.SessionStateRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *getticket.UseCase {
		return getticket.NewUseCase(
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketMemberRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *listtickets.UseCase {
		return listtickets.NewUseCase(
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketMemberRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *getboard.UseCase {
		return getboard.NewUseCase(
			di.Resolve[output.ProjectRepository](s),
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketMemberRepository](s),
			di.Resolve[output.ProjectMemberRepository](s),
			deps.Platform.ProjectRole,
			di.Resolve[output.PermissionEnforcer](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *deleteticket.UseCase {
		return deleteticket.NewUseCase(
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketVariableOverlayRepository](s),
			deps.TxMgr,
			deps.Broadcast,
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *addlabel.UseCase {
		return addlabel.NewUseCase(
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.TicketRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *removelabel.UseCase {
		return removelabel.NewUseCase(
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.TicketRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *listlabels.UseCase {
		return listlabels.NewUseCase(
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.TicketRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *addrelation.UseCase {
		return addrelation.NewUseCase(
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.TicketRepository](s),
			deps.Broadcast,
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *removerelation.UseCase {
		return removerelation.NewUseCase(
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.TicketRepository](s),
			deps.Broadcast,
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *listrelations.UseCase {
		return listrelations.NewUseCase(
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.TicketRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *createthread.UseCase {
		return createthread.NewUseCase(
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.TicketRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *listthreads.UseCase {
		return listthreads.NewUseCase(
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.TicketRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *overlayslist.UseCase {
		return overlayslist.NewUseCase(
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketVariableOverlayRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *overlaysupsert.UseCase {
		return overlaysupsert.NewUseCase(
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.VCSRepositoryLinkRepository](s),
			di.Resolve[output.TicketVariableOverlayRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *overlaysdelete.UseCase {
		return overlaysdelete.NewUseCase(
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketVariableOverlayRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *setvaluetarget.UseCase {
		return setvaluetarget.NewUseCase(di.Resolve[output.TicketRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *setrunmode.UseCase {
		return setrunmode.NewUseCase(di.Resolve[output.TicketRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *listevents.UseCase {
		return listevents.NewUseCase(
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketEventRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *createmessage.UseCase {
		return createmessage.NewUseCase(di.Resolve[output.TicketRepository](s), deps.Broadcast)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *listmessages.UseCase {
		return listmessages.NewUseCase(di.Resolve[output.TicketRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *updateticket.UseCase {
		return updateticket.NewUseCase(
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketAgentRepository](s),
			di.Resolve[output.OrgAgentRepository](s),
			di.Resolve[ticketmove.TicketMoveService](s),
			deps.TxMgr,
			deps.Platform.JobQueue,
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *assignmember.UseCase {
		return assignmember.NewUseCase(
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.ProjectMemberRepository](s),
			di.Resolve[output.TicketMemberRepository](s),
			deps.Broadcast,
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *unassignmember.UseCase {
		return unassignmember.NewUseCase(
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketMemberRepository](s),
			deps.Broadcast,
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *listmembers.UseCase {
		return listmembers.NewUseCase(
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketMemberRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *publishticket.UseCase {
		return publishticket.NewUseCase(
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketEventRepository](s),
			deps.VCSRegistry,
			di.Resolve[ticketmove.TicketMoveService](s),
		)
	})
}

func registerChatUseCases(c *di.Container, deps RegisterDeps) {
	di.Register(c, di.Scoped, func(s *di.Scope) *createconversation.UseCase {
		return createconversation.NewUseCase(di.Resolve[output.ChatRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *getconversation.UseCase {
		return getconversation.NewUseCase(di.Resolve[output.ChatRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *listconversations.UseCase {
		return listconversations.NewUseCase(di.Resolve[output.ChatRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *updateconversation.UseCase {
		return updateconversation.NewUseCase(di.Resolve[output.ChatRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *archiveconversation.UseCase {
		return archiveconversation.NewUseCase(di.Resolve[output.ChatRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *listchatmessages.UseCase {
		return listchatmessages.NewUseCase(di.Resolve[output.ChatRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *getchatmessage.UseCase {
		return getchatmessage.NewUseCase(di.Resolve[output.ChatRepository](s))
	})

	// Write tools delegate to the org-scoped use cases resolved from the same
	// scope, so they inherit the request's organization automatically. Optional
	// hosted-VCS use cases are wired only when configured; the GitHub tools then
	// report "not configured" instead of panicking.
	di.Register(c, di.Scoped, func(s *di.Scope) interfaces.AssistantWritesService {
		wd := assistantwrites.Deps{
			CreateTicket:    di.Resolve[*createticket.UseCase](s),
			UpdateTicket:    di.Resolve[*updateticket.UseCase](s),
			DeleteTicket:    di.Resolve[*deleteticket.UseCase](s),
			TicketMove:      di.Resolve[ticketmove.TicketMoveService](s),
			Tickets:         di.Resolve[output.TicketRepository](s),
			Trackers:        di.Resolve[output.TicketTrackerRepository](s),
			CreateProject:   di.Resolve[*createproject.UseCase](s),
			UpdateProject:   di.Resolve[*updateproject.UseCase](s),
			DeleteProject:   di.Resolve[*deleteproject.UseCase](s),
			ListProjects:    di.Resolve[*listprojects.UseCase](s),
			Templates:       deps.Platform.Template,
			CreateAgent:     di.Resolve[*createagent.UseCase](s),
			UpdateAgent:     di.Resolve[*updateagent.UseCase](s),
			DeleteAgent:     di.Resolve[*deleteagent.UseCase](s),
			ListAgents:      di.Resolve[*listagents.UseCase](s),
			LinkSkill:       di.Resolve[*linkagentskill.UseCase](s),
			UnlinkSkill:     di.Resolve[*unlinkagentskill.UseCase](s),
			CreateDirective: di.Resolve[*createdirective.UseCase](s),
			UpdateDirective: di.Resolve[*updatedirective.UseCase](s),
			DeleteDirective: di.Resolve[*deletedirective.UseCase](s),
			ListDirectives:  di.Resolve[*listorgdirectives.UseCase](s),
			CreateSkill:     di.Resolve[*createskill.UseCase](s),
			UpdateSkill:     di.Resolve[*updateskill.UseCase](s),
			DeleteSkill:     di.Resolve[*deleteskill.UseCase](s),
			ListSkills:      di.Resolve[*listskills.UseCase](s),
			UpsertMCPServer: di.Resolve[*mcpupsert.UseCase](s),
			DeleteMCPServer: di.Resolve[*mcpdelete.UseCase](s),
			ListMCPServers:  di.Resolve[*mcplist.UseCase](s),
			LinkMCPServer:   di.Resolve[*mcplink.UseCase](s),
			UnlinkMCPServer: di.Resolve[*mcpunlink.UseCase](s),
			Log:             deps.Logger,
		}
		if uc, ok := di.TryResolve[*mcpoauthstart.UseCase](s); ok {
			wd.StartMCPOAuth = uc
		}
		if uc, ok := di.TryResolve[*initializerepo.UseCase](s); ok {
			wd.InitializeRepo = uc
		}
		if uc, ok := di.TryResolve[*startoauth.UseCase](s); ok {
			wd.StartGitHubOAuth = uc
		}
		if uc, ok := di.TryResolve[*listinstallations.UseCase](s); ok {
			wd.ListGitHubInstallations = uc
		}
		if uc, ok := di.TryResolve[*listforinstallation.UseCase](s); ok {
			wd.ListGitHubRepos = uc
		}
		if uc, ok := di.TryResolve[*createlink.UseCase](s); ok {
			wd.LinkGitHubRepo = uc
		}
		if uc, ok := di.TryResolve[*listrepolinks.UseCase](s); ok {
			wd.ListProjectLinks = uc
		}
		return assistantwrites.NewService(wd)
	})

	di.Register(c, di.Scoped, func(s *di.Scope) interfaces.AssistantPlanService {
		return assistantplan.NewService(
			di.Resolve[*generatebacklog.UseCase](s),
			di.Resolve[*createbacklog.UseCase](s),
			deps.Logger,
		)
	})

	di.Register(c, di.Scoped, func(s *di.Scope) *sendchatmessage.UseCase {
		var (
			mcpProvider output.MCPProvider
			mcpServers  interfaces.MCPServersService
		)
		if deps.MCPEnabled {
			mcpProvider = deps.MCPProvider
			mcpServers = di.Resolve[interfaces.MCPServersService](s)
		}
		return sendchatmessage.NewUseCase(
			di.Resolve[output.ChatRepository](s),
			agentloophatsu.New(agentloophatsu.Config{
				MaxIterations: deps.Chat.MaxIterations,
				MaxWallClock:  time.Duration(deps.Chat.MaxMinutesTimeout) * time.Minute,
			}, deps.Logger),
			deps.LLMRegistry.StrictRoutingClient(),
			di.Resolve[interfaces.AssistantReadsService](s),
			di.Resolve[interfaces.AssistantWritesService](s),
			di.Resolve[interfaces.AssistantPlanService](s),
			deps.WebSearch,
			sendchatmessage.Options{
				DefaultModel:     deps.Chat.DefaultModel,
				LeaseTimeout:     time.Duration(deps.Chat.MaxMinutesLease) * time.Minute,
				MaxMessages:      deps.Chat.MaxHistoryMessages,
				MaxHistoryTokens: deps.Chat.MaxHistoryTokens,
			},
		).WithMCP(mcpProvider, mcpServers)
	})
}

func registerSessionUseCases(c *di.Container, deps RegisterDeps) {
	// When chat is off, still need writes for naoki_ask_user on sessions.
	if !deps.Chat.Enabled {
		di.Register(c, di.Scoped, func(s *di.Scope) interfaces.AssistantWritesService {
			wd := assistantwrites.Deps{
				CreateTicket: di.Resolve[*createticket.UseCase](s),
				UpdateTicket: di.Resolve[*updateticket.UseCase](s),
				DeleteTicket: di.Resolve[*deleteticket.UseCase](s),
				TicketMove:   di.Resolve[ticketmove.TicketMoveService](s),
				Tickets:      di.Resolve[output.TicketRepository](s),
				Trackers:     di.Resolve[output.TicketTrackerRepository](s),
				Log:          deps.Logger,
			}
			return assistantwrites.NewService(wd)
		})
	}

	di.Register(c, di.Scoped, func(s *di.Scope) interfaces.SessionAgentService {
		var lifecycle interfaces.EnvironmentLifecycleService
		var envs output.EnvironmentRepository
		if uc, ok := di.TryResolve[interfaces.EnvironmentLifecycleService](s); ok {
			lifecycle = uc
		}
		if repo, ok := di.TryResolve[output.EnvironmentRepository](s); ok {
			envs = repo
		}
		var writes interfaces.AssistantWritesService
		if w, ok := di.TryResolve[interfaces.AssistantWritesService](s); ok {
			writes = w
		}
		return sessionagent.NewService(sessionagent.Deps{
			Writes:        writes,
			Lifecycle:     lifecycle,
			Tickets:       di.Resolve[output.TicketRepository](s),
			Trackers:      di.Resolve[output.TicketTrackerRepository](s),
			Links:         di.Resolve[output.VCSRepositoryLinkRepository](s),
			Installations: deps.Platform.VCSInstallation,
			VCS:           deps.VCSRegistry,
			Envs:          envs,
			Provider:      deps.EnvironmentsProvider,
			LLM:           deps.LLMRegistry.StrictRoutingClient(),
			Loop: agentloophatsu.New(agentloophatsu.Config{
				MaxIterations: deps.Sessions.MaxIterations,
				MaxWallClock:  time.Duration(deps.Sessions.MaxMinutesTimeout) * time.Minute,
			}, deps.Logger),
			EnvTTL:            time.Duration(deps.Sessions.EnvTTLHours) * time.Hour,
			BootWait:          time.Duration(deps.Sessions.MaxMinutesTimeout) * time.Minute,
			EnvironmentDomain: deps.EnvironmentDomain,
			PublicBaseURL:     deps.EnvironmentPublicBaseURL,
		})
	})

	di.Register(c, di.Scoped, func(s *di.Scope) *createsession.UseCase {
		return createsession.NewUseCase(
			di.Resolve[output.ProjectRepository](s),
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketMemberRepository](s),
			di.Resolve[output.SessionStateRepository](s),
			deps.Broadcast,
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *getsession.UseCase {
		return getsession.NewUseCase(
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketMemberRepository](s),
			di.Resolve[output.SessionStateRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *listsessions.UseCase {
		return listsessions.NewUseCase(
			di.Resolve[output.ProjectRepository](s),
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketMemberRepository](s),
			di.Resolve[output.SessionStateRepository](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *transitionsession.UseCase {
		var lifecycle interfaces.EnvironmentLifecycleService
		var envs output.EnvironmentRepository
		if uc, ok := di.TryResolve[interfaces.EnvironmentLifecycleService](s); ok {
			lifecycle = uc
		}
		if repo, ok := di.TryResolve[output.EnvironmentRepository](s); ok {
			envs = repo
		}
		return transitionsession.NewUseCase(
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketMemberRepository](s),
			di.Resolve[output.SessionStateRepository](s),
			envs,
			lifecycle,
			deps.Broadcast,
			time.Duration(deps.Sessions.MaxMinutesLease)*time.Minute,
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *sendsessionmessage.UseCase {
		var envs output.EnvironmentRepository
		if repo, ok := di.TryResolve[output.EnvironmentRepository](s); ok {
			envs = repo
		}
		return sendsessionmessage.NewUseCase(
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketMemberRepository](s),
			di.Resolve[output.SessionStateRepository](s),
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.VCSRepositoryLinkRepository](s),
			envs,
			di.Resolve[interfaces.SessionAgentService](s),
			deps.LLMRegistry.StrictRoutingClient(),
			sendsessionmessage.Options{
				DefaultModel:               deps.Sessions.DefaultModel,
				LeaseTimeout:               time.Duration(deps.Sessions.MaxMinutesLease) * time.Minute,
				MaxMessages:                deps.Sessions.MaxHistoryMessages,
				MaxHistoryTokens:           deps.Sessions.MaxHistoryTokens,
				WorklogSnapshotEveryNTurns: deps.Sessions.WorklogSnapshotEveryNTurns,
				EnvTTL:                     time.Duration(deps.Sessions.EnvTTLHours) * time.Hour,
				EnvironmentDomain:          deps.EnvironmentDomain,
				PublicBaseURL:              deps.EnvironmentPublicBaseURL,
			},
		)
	})
}

