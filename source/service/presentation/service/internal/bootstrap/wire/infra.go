package wire

import (
	"database/sql"
	"fmt"
	"os"
	"strings"

	"naokiagents/service/adapters/authprovider/supabase"
	supabasebroadcastpublisher "naokiagents/service/adapters/broadcastpublisher/supabase"
	"naokiagents/service/adapters/emailsender/smtp"
	authprovision "naokiagents/service/core/application/services/authprovision"
	broadcastsvc "naokiagents/service/core/application/services/broadcast"
	jobdispatchsvc "naokiagents/service/core/application/services/jobdispatch"
	ticketeventappendsvc "naokiagents/service/core/application/services/ticketeventappend"
	organizationinvitesvc "naokiagents/service/core/application/services/organizationinvite"
	organizationmembership "naokiagents/service/core/application/services/organizationmembership"
	"naokiagents/service/core/application/interfaces"
	jobqueuepg "naokiagents/service/adapters/jobqueue/postgresql"
	yamlparser "naokiagents/service/adapters/naokifileparser/yaml"
	"naokiagents/service/adapters/permissionenforcer"
	acctrepo "naokiagents/service/adapters/repositories/accountrepository/postgresql"
	inviterepo "naokiagents/service/adapters/repositories/invitetokenrepository/postgresql"
	naokifilevirtualsrepo "naokiagents/service/adapters/repositories/naokifilerepository/postgresql"
	orgrepo "naokiagents/service/adapters/repositories/organizationrepository/postgresql"
	orgrolerepo "naokiagents/service/adapters/repositories/orgrolerepository/postgresql"
	prjrolerepo "naokiagents/service/adapters/repositories/prjrolerepository/postgresql"
	projectenvrepo "naokiagents/service/adapters/repositories/projectenvrepository/postgresql"
	projectmemberrepo "naokiagents/service/adapters/repositories/projectmemberrepository/postgresql"
	projectrepo "naokiagents/service/adapters/repositories/projectrepository/postgresql"
	projectsecretvault "naokiagents/service/adapters/repositories/projectsecretvault/postgresql"
	repoimgrepo "naokiagents/service/adapters/repositories/repoimagebuildrepository/postgresql"
	templaterepo "naokiagents/service/adapters/repositories/templaterepository/postgresql"
	orgsubstatusrepo "naokiagents/service/adapters/repositories/orgsubstatusrepository/postgresql"
	tkteventrepo "naokiagents/service/adapters/repositories/ticketeventrepository/postgresql"
	ticketrepo "naokiagents/service/adapters/repositories/ticketrepository/postgresql"
	trackerrepo "naokiagents/service/adapters/repositories/tickettrackerrepository/postgresql"
	installrepo "naokiagents/service/adapters/repositories/vcsinstallationrepository/postgresql"
	linkrepo "naokiagents/service/adapters/repositories/vcsrepositorylinkrepository/postgresql"
	reporepo "naokiagents/service/adapters/repositories/vcsrepositoryrepository/postgresql"
	identityrepo "naokiagents/service/adapters/repositories/vcsuseridentityrepository/postgresql"
	pgtx "naokiagents/service/adapters/txmanager/postgresql"
	ghvcs "naokiagents/service/adapters/vcsprovider/github"
	webfetch "naokiagents/service/adapters/webfetch/readability"
	websearch "naokiagents/service/adapters/websearch/tavily"
	declaredreqs "naokiagents/service/core/application/services/projects"
	signin "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signin"
	signup "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signup"
	sendotp "naokiagents/service/core/application/usecases/identity/capabilities/otp/send"
	verifyotp "naokiagents/service/core/application/usecases/identity/capabilities/otp/verify"
	createorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/create"
	deleteorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/delete"
	getorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/get"
	listorganizations "naokiagents/service/core/application/usecases/organizations/resources/organizations/list"
	acceptinvite "naokiagents/service/core/application/usecases/organizations/capabilities/invites/accept"
	cancelinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/cancel"
	previewinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/preview"
	createinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/create"
	listinvites "naokiagents/service/core/application/usecases/organizations/resources/invites/list"
	listorganizationmembers "naokiagents/service/core/application/usecases/organizations/resources/members/list"
	removeorganizationmember "naokiagents/service/core/application/usecases/organizations/resources/members/remove"
	updateorganizationmember "naokiagents/service/core/application/usecases/organizations/resources/members/update"
	listorganizationroles "naokiagents/service/core/application/usecases/organizations/resources/roles/list"
	updateorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/update"
	createproject "naokiagents/service/core/application/usecases/projects/create"
	deleteproject "naokiagents/service/core/application/usecases/projects/delete"
	adddirectives "naokiagents/service/core/application/usecases/projects/directives/add"
	listdirectives "naokiagents/service/core/application/usecases/projects/directives/list"
	removedirectives "naokiagents/service/core/application/usecases/projects/directives/remove"
	envsdelete "naokiagents/service/core/application/usecases/projects/envs/delete"
	envslist "naokiagents/service/core/application/usecases/projects/envs/list"
	envsupsert "naokiagents/service/core/application/usecases/projects/envs/upsert"
	getproject "naokiagents/service/core/application/usecases/projects/get"
	listprojects "naokiagents/service/core/application/usecases/projects/list"
	addprojectmember "naokiagents/service/core/application/usecases/projects/members/add"
	listprojectmembers "naokiagents/service/core/application/usecases/projects/members/list"
	removeprojectmember "naokiagents/service/core/application/usecases/projects/members/remove"
	updateprojectmember "naokiagents/service/core/application/usecases/projects/members/update"
	listprojectroles "naokiagents/service/core/application/usecases/projects/roles/list"
	secretsdelete "naokiagents/service/core/application/usecases/projects/secrets/delete"
	secretslist "naokiagents/service/core/application/usecases/projects/secrets/list"
	secretsupsert "naokiagents/service/core/application/usecases/projects/secrets/upsert"
	createticket "naokiagents/service/core/application/usecases/tickets/create"
	deleteticket "naokiagents/service/core/application/usecases/tickets/delete"
	getticket "naokiagents/service/core/application/usecases/tickets/get"
	addlabel "naokiagents/service/core/application/usecases/tickets/labels/add"
	listlabels "naokiagents/service/core/application/usecases/tickets/labels/list"
	removelabel "naokiagents/service/core/application/usecases/tickets/labels/remove"
	listtickets "naokiagents/service/core/application/usecases/tickets/list"
	createmessage "naokiagents/service/core/application/usecases/tickets/messages/create"
	listmessages "naokiagents/service/core/application/usecases/tickets/messages/list"
	addrelation "naokiagents/service/core/application/usecases/tickets/relations/add"
	listrelations "naokiagents/service/core/application/usecases/tickets/relations/list"
	removerelation "naokiagents/service/core/application/usecases/tickets/relations/remove"
	createthread "naokiagents/service/core/application/usecases/tickets/threads/create"
	listthreads "naokiagents/service/core/application/usecases/tickets/threads/list"
	deletetracker "naokiagents/service/core/application/usecases/tickets/trackers/delete"
	gettracker "naokiagents/service/core/application/usecases/tickets/trackers/get"
	listtrackers "naokiagents/service/core/application/usecases/tickets/trackers/list"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/postgresql"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
	"naokiagents/service/presentation/service/internal/bootstrap/logging"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func WireInfra(cfg config.Config, d *dependencies.Dependencies) (*state, error) {
	if cfg.Application.PublishableKey == "" {
		return nil, fmt.Errorf("SUPABASE_PUBLISHABLE_KEY is required")
	}

	// ── Database ─────────────────────────────────────────────────
	db, err := sql.Open("pgx", cfg.Application.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("ping database: %w", err)
	}
	d.DB = db

	logger := logging.BuildLogger(cfg, db)

	envProvider, err := buildEnvironmentsProvider(cfg.Environments, cfg.Jobs.Eval.Image)
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	d.Infra.EnvironmentsProvider = envProvider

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
	txMgr := pgtx.NewTxManager(pg)

	// ── Repositories ─────────────────────────────────────────────
	r := &d.Repos
	r.Account = acctrepo.NewRepository(pg)
	r.Organization = orgrepo.NewRepository(pg)
	r.OrgRole = orgrolerepo.NewRepository(pg)
	r.ProjectMember = projectmemberrepo.NewRepository(pg)
	r.ProjectRole = prjrolerepo.NewRepository(pg)
	r.InviteToken = inviterepo.NewRepository(pg)
	r.Project = projectrepo.NewRepository(pg)
	r.TicketTracker = trackerrepo.NewRepository(pg)
	r.Ticket = ticketrepo.NewRepository(pg)
	d.Services.Broadcast = broadcastsvc.New(d.Infra.BroadcastPublisher)
	r.VCSInstallation = installrepo.NewRepository(pg)
	r.VCSUserIdentity = identityrepo.NewRepository(pg)
	r.VCSRepository = reporepo.NewRepository(pg)
	r.VCSRepoLink = linkrepo.NewRepository(pg)
	r.RepoImageBuild = repoimgrepo.NewRepository(pg)
	r.Naokifile = naokifilevirtualsrepo.NewRepository(pg)
	r.TicketEvent = tkteventrepo.NewRepository(pg)
	r.ProjectEnv = projectenvrepo.NewRepository(pg)
	r.Template = templaterepo.NewRepository(pg)
	r.OrgSubStatus = orgsubstatusrepo.NewRepository(pg)

	if cfg.Secrets.ProjectKey != "" {
		v, err := projectsecretvault.New(pg, cfg.Secrets.ProjectKey, cfg.Secrets.ProjectKeyID)
		if err != nil {
			return nil, fmt.Errorf("init project secret vault: %w", err)
		}
		r.ProjectSecretVault = v
	}

	parser := yamlparser.New()
	imgBuilder, err := buildImageBuilder(cfg.Environments.OCI.ImageBuildImpl, cfg.Environments.OCI.Registry, cfg.Environments.OCI.AdvertisedRegistry, cfg.Environments.OCI.RepositoryPrefix)
	if err != nil {
		return nil, err
	}

	jobQueueAll := jobqueuepg.NewRepository(pg)
	d.Services.JobDispatch = jobdispatchsvc.New(jobQueueAll)
	d.Services.TicketEventAppend = ticketeventappendsvc.New(r.TicketEvent, d.Services.Broadcast)

	// ── VCS provider (app-level) ─────────────────────────────────
	var vcsAppClient output.VCSAppClient
	if cfg.GitHub.App.AppID != 0 && cfg.GitHub.App.PrivateKeyPath != "" {
		keyPEM, err := os.ReadFile(cfg.GitHub.App.PrivateKeyPath)
		if err != nil {
			return nil, fmt.Errorf("read GitHub private key: %w", err)
		}
		reg, err := ghvcs.NewRegistry(ghvcs.Config{
			AppID:         cfg.GitHub.App.AppID,
			PrivateKeyPEM: keyPEM,
			WebhookSecret: cfg.GitHub.App.WebhookSecret,
		})
		if err != nil {
			return nil, fmt.Errorf("init GitHub VCS registry: %w", err)
		}
		d.Infra.VCSRegistry = reg
		vcsAppClient = reg
	}

	// ── Identity ─────────────────────────────────────────────────
	d.Services.OrganizationMembership = organizationmembership.NewService(r.Organization)
	d.Services.AuthProvision = authprovision.NewService(txMgr, r.Account, r.Organization, d.Services.OrganizationMembership)
	d.UseCases.Signup = signup.NewUseCase(auth, d.Services.AuthProvision)
	d.UseCases.Signin = signin.NewUseCase(auth, d.Services.AuthProvision)
	d.UseCases.SendOTP = sendotp.NewUseCase(auth)
	d.UseCases.VerifyOTP = verifyotp.NewUseCase(auth, d.Services.AuthProvision)
	d.UseCases.ListMyOrganizations = listorganizations.NewUseCase(r.Organization)

	// ── Organization use cases ───────────────────────────────────
	d.UseCases.CreateOrganization = createorganization.NewUseCase(r.Organization, txMgr, d.Services.OrganizationMembership)
	d.UseCases.GetOrganization = getorganization.NewUseCase(r.Organization)
	d.UseCases.UpdateOrganization = updateorganization.NewUseCase(r.Organization)
	d.UseCases.DeleteOrganization = deleteorganization.NewUseCase(r.Organization)

	var emailSender output.EmailSender
	if cfg.SMTP.Host != "" {
		emailSender = smtp.NewSender(smtp.Config{
			Host: cfg.SMTP.Host, Port: cfg.SMTP.Port,
			User: cfg.SMTP.User, Pass: cfg.SMTP.Pass,
		})
	}

	d.UseCases.ListOrgMembers = listorganizationmembers.NewUseCase(r.Organization, r.Account)
	d.Services.OrganizationInvite = organizationinvitesvc.NewService(r.InviteToken)

	d.UseCases.ListOrgInvites = listinvites.NewUseCase(r.InviteToken)
	var inviteDispatch interfaces.JobDispatchService
	if emailSender != nil {
		inviteDispatch = d.Services.JobDispatch
	}
	d.UseCases.InviteOrgMember = createinvite.NewUseCase(r.OrgRole, r.InviteToken, inviteDispatch, txMgr, cfg.Application.OrganizationInvitationCallback, cfg.SMTP.OutboundNotifyFrom)
	d.UseCases.PreviewOrgInvite = previewinvite.NewUseCase(d.Services.OrganizationInvite, r.Organization)
	d.UseCases.CancelOrgInvite = cancelinvite.NewUseCase(r.InviteToken)
	d.UseCases.AcceptOrgInvite = acceptinvite.NewUseCase(r.Organization, d.Services.OrganizationInvite, r.InviteToken, txMgr)
	d.UseCases.UpdateOrgMember = updateorganizationmember.NewUseCase(r.Organization)
	d.UseCases.RemoveOrgMember = removeorganizationmember.NewUseCase(r.Organization, r.ProjectMember, txMgr)
	d.UseCases.ListOrgRoles = listorganizationroles.NewUseCase(r.OrgRole)

	// ── Project member use cases ─────────────────────────────────
	d.UseCases.ListProjectMembers = listprojectmembers.NewUseCase(r.ProjectMember)
	d.UseCases.AddProjectMember = addprojectmember.NewUseCase(r.ProjectMember, r.ProjectRole, r.Organization, r.Project)
	d.UseCases.UpdateProjectMember = updateprojectmember.NewUseCase(r.ProjectMember, r.ProjectRole)
	d.UseCases.RemoveProjectMember = removeprojectmember.NewUseCase(r.ProjectMember)
	d.UseCases.ListProjectRoles = listprojectroles.NewUseCase(r.ProjectRole)

	// ── Permission enforcer ──────────────────────────────────────
	d.Infra.PermissionEnforcer = permissionenforcer.New(r.Organization, r.OrgRole, r.Project, r.ProjectMember, r.ProjectRole)

	// ── Project use cases ────────────────────────────────────────
	d.UseCases.CreateProject = createproject.NewUseCase(r.Project, r.TicketTracker)
	d.UseCases.ListProjects = listprojects.NewUseCase(r.Project)
	d.UseCases.GetProject = getproject.NewUseCase(r.Project)
	d.UseCases.DeleteProject = deleteproject.NewUseCase(r.Project)
	d.UseCases.AddProjectDirectives = adddirectives.NewUseCase(r.Project)
	d.UseCases.ListProjectDirectives = listdirectives.NewUseCase(r.Project)
	d.UseCases.RemoveProjectDirective = removedirectives.NewUseCase(r.Project)

	d.UseCases.ListProjectEnvs = envslist.NewUseCase(r.Project, r.ProjectEnv)
	d.UseCases.UpsertProjectEnv = envsupsert.NewUseCase(r.Project, r.ProjectEnv)
	d.UseCases.DeleteProjectEnv = envsdelete.NewUseCase(r.Project, r.ProjectEnv)
	if r.ProjectSecretVault != nil {
		d.UseCases.ListProjectSecrets = secretslist.NewUseCase(r.Project, r.ProjectSecretVault)
		d.UseCases.UpsertProjectSecret = secretsupsert.NewUseCase(r.Project, r.ProjectSecretVault)
		d.UseCases.DeleteProjectSecret = secretsdelete.NewUseCase(r.Project, r.ProjectSecretVault)
		d.Services.DeclaredRequirements = declaredreqs.NewService(r.Project, r.VCSRepoLink, r.Naokifile, parser, r.ProjectEnv, r.ProjectSecretVault)
	}

	// ── Tracker & ticket use cases ───────────────────────────────
	d.UseCases.ListTicketTrackers = listtrackers.NewUseCase(r.Project, r.TicketTracker)
	d.UseCases.GetTicketTracker = gettracker.NewUseCase(r.TicketTracker)
	d.UseCases.DeleteTicketTracker = deletetracker.NewUseCase(r.TicketTracker)

	d.UseCases.CreateTicket = createticket.NewUseCase(r.TicketTracker, r.Ticket, d.Services.Broadcast)
	// CreateProjectFromBacklog is wired in WireWorkers — it needs InitializeVCSRepository.
	d.UseCases.GetTicket = getticket.NewUseCase(r.TicketTracker, r.Ticket)
	d.UseCases.ListTickets = listtickets.NewUseCase(r.TicketTracker, r.Ticket)
	// UpdateTicket receives TicketMove in WireWorkers after the service is built.
	d.UseCases.DeleteTicket = deleteticket.NewUseCase(r.TicketTracker, r.Ticket, d.Services.Broadcast)

	d.UseCases.AddTicketLabel = addlabel.NewUseCase(r.TicketTracker, r.Ticket)
	d.UseCases.RemoveTicketLabel = removelabel.NewUseCase(r.TicketTracker, r.Ticket)
	d.UseCases.ListTicketLabels = listlabels.NewUseCase(r.TicketTracker, r.Ticket)
	d.UseCases.AddTicketRelation = addrelation.NewUseCase(r.TicketTracker, r.Ticket, d.Services.Broadcast)
	d.UseCases.RemoveTicketRelation = removerelation.NewUseCase(r.TicketTracker, r.Ticket, d.Services.Broadcast)
	d.UseCases.ListTicketRelations = listrelations.NewUseCase(r.TicketTracker, r.Ticket)
	d.UseCases.CreateTicketThread = createthread.NewUseCase(r.TicketTracker, r.Ticket)
	d.UseCases.ListTicketThreads = listthreads.NewUseCase(r.TicketTracker, r.Ticket)
	d.UseCases.CreateTicketMessage = createmessage.NewUseCase(r.Ticket, d.Services.Broadcast)
	d.UseCases.ListTicketMessages = listmessages.NewUseCase(r.Ticket)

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

	return &state{
		logger:       logger,
		txMgr:        txMgr,
		jobQueueAll:  jobQueueAll,
		parser:       parser,
		imgBuilder:   imgBuilder,
		emailSender:  emailSender,
		vcsAppClient: vcsAppClient,
	}, nil
}
