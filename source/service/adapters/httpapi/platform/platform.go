package platform

import (
	"net/http"

	authpkg "naokiagents/service/adapters/httpapi/platform/handlers/auth"
	backlogpkg "naokiagents/service/adapters/httpapi/platform/handlers/backlog"
	catalogpkg "naokiagents/service/adapters/httpapi/platform/handlers/catalog"
	integrationspkg "naokiagents/service/adapters/httpapi/platform/handlers/integrations"
	jobspkg "naokiagents/service/adapters/httpapi/platform/handlers/jobs"
	orgspkg "naokiagents/service/adapters/httpapi/platform/handlers/organizations"
	projectmemberspkg "naokiagents/service/adapters/httpapi/platform/handlers/projectmembers"
	projectruntimepkg "naokiagents/service/adapters/httpapi/platform/handlers/projectruntime"
	projectspkg "naokiagents/service/adapters/httpapi/platform/handlers/projects"
	repositoriespkg "naokiagents/service/adapters/httpapi/platform/handlers/repositories"
	rolespkg "naokiagents/service/adapters/httpapi/platform/handlers/roles"
	ticketspkg "naokiagents/service/adapters/httpapi/platform/handlers/tickets"
	webhookspkg "naokiagents/service/adapters/httpapi/platform/handlers/webhooks"
	"naokiagents/service/adapters/httpapi/platform/internal/middleware"
	declaredreqs "naokiagents/service/core/application/services/projects"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	generatebacklog "naokiagents/service/core/application/usecases/backlog/generate"
	signin "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signin"
	signup "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signup"
	sendotp "naokiagents/service/core/application/usecases/identity/capabilities/otp/send"
	verifyotp "naokiagents/service/core/application/usecases/identity/capabilities/otp/verify"
	listbyticket "naokiagents/service/core/application/usecases/orchestrator/listbyticket"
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
	createagent "naokiagents/service/core/application/usecases/organizations/resources/agents/create"
	deleteagent "naokiagents/service/core/application/usecases/organizations/resources/agents/delete"
	getagent "naokiagents/service/core/application/usecases/organizations/resources/agents/get"
	linkagentskill "naokiagents/service/core/application/usecases/organizations/resources/agents/linkskill"
	listagents "naokiagents/service/core/application/usecases/organizations/resources/agents/list"
	unlinkagentskill "naokiagents/service/core/application/usecases/organizations/resources/agents/unlinkskill"
	updateagent "naokiagents/service/core/application/usecases/organizations/resources/agents/update"
	createdirective "naokiagents/service/core/application/usecases/organizations/resources/directives/create"
	deletedirective "naokiagents/service/core/application/usecases/organizations/resources/directives/delete"
	getdirective "naokiagents/service/core/application/usecases/organizations/resources/directives/get"
	listorgdirectives "naokiagents/service/core/application/usecases/organizations/resources/directives/list"
	updatedirective "naokiagents/service/core/application/usecases/organizations/resources/directives/update"
	createskill "naokiagents/service/core/application/usecases/organizations/resources/skills/create"
	deleteskill "naokiagents/service/core/application/usecases/organizations/resources/skills/delete"
	getskill "naokiagents/service/core/application/usecases/organizations/resources/skills/get"
	listskills "naokiagents/service/core/application/usecases/organizations/resources/skills/list"
	updateskill "naokiagents/service/core/application/usecases/organizations/resources/skills/update"
	createproject "naokiagents/service/core/application/usecases/projects/create"
	createfrombacklog "naokiagents/service/core/application/usecases/projects/createfrombacklog"
	deleteproject "naokiagents/service/core/application/usecases/projects/delete"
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
	listevents "naokiagents/service/core/application/usecases/tickets/resources/events/list"
	addrelation "naokiagents/service/core/application/usecases/tickets/relations/add"
	listrelations "naokiagents/service/core/application/usecases/tickets/relations/list"
	removerelation "naokiagents/service/core/application/usecases/tickets/relations/remove"
	createthread "naokiagents/service/core/application/usecases/tickets/threads/create"
	listthreads "naokiagents/service/core/application/usecases/tickets/threads/list"
	deletetracker "naokiagents/service/core/application/usecases/tickets/trackers/delete"
	gettracker "naokiagents/service/core/application/usecases/tickets/trackers/get"
	listtrackers "naokiagents/service/core/application/usecases/tickets/trackers/list"
	updateticket "naokiagents/service/core/application/usecases/tickets/update"
	completeinstall "naokiagents/service/core/application/usecases/vcs/installations/complete"
	listuserinstallations "naokiagents/service/core/application/usecases/vcs/installations/list"
	startinstall "naokiagents/service/core/application/usecases/vcs/installations/start"
	completeuseroauth "naokiagents/service/core/application/usecases/vcs/oauth/complete"
	startuseroauth "naokiagents/service/core/application/usecases/vcs/oauth/start"
	initializerepo "naokiagents/service/core/application/usecases/vcs/repositories/initialize"
	linkrepository "naokiagents/service/core/application/usecases/vcs/repositories/link"
	listinstallationrepositories "naokiagents/service/core/application/usecases/vcs/repositories/list_installation"
	listrepositorylinks "naokiagents/service/core/application/usecases/vcs/repositories/list_links"
	unlinkrepository "naokiagents/service/core/application/usecases/vcs/repositories/unlink"
	installationevent "naokiagents/service/core/application/usecases/vcs/webhooks/installation"
	issuecommentevent "naokiagents/service/core/application/usecases/vcs/webhooks/issuecomment"
	pullrequestreviewevent "naokiagents/service/core/application/usecases/vcs/webhooks/prreview"
	pullrequestreviewcommentevent "naokiagents/service/core/application/usecases/vcs/webhooks/prreviewcomment"
	pullrequestevent "naokiagents/service/core/application/usecases/vcs/webhooks/pullrequest"
	pushevent "naokiagents/service/core/application/usecases/vcs/webhooks/push"
	"naokiagents/service/core/ports/output"
)

type BacklogHandler = backlogpkg.Handler
type AuthHandler = authpkg.Handler
type OrganizationsHandler = orgspkg.Handler
type ProjectMembersHandler = projectmemberspkg.Handler
type ProjectsHandler = projectspkg.Handler
type ProjectRuntimeHandler = projectruntimepkg.Handler
type RolesHandler = rolespkg.Handler
type TicketsHandler = ticketspkg.Handler
type WebhooksHandler = webhookspkg.Handler
type IntegrationsHandler = integrationspkg.Handler
type JobsHandler = jobspkg.Handler
type RepositoriesHandler = repositoriespkg.Handler
type CatalogHandler = catalogpkg.Handler

func NewProjectRuntimeHandler(
	listEnvs *envslist.UseCase,
	upsertEnv *envsupsert.UseCase,
	deleteEnv *envsdelete.UseCase,
	listSecrets *secretslist.UseCase,
	upsertSecret *secretsupsert.UseCase,
	deleteSecret *secretsdelete.UseCase,
	declaredRequirements declaredreqs.Service,
) *ProjectRuntimeHandler {
	return projectruntimepkg.NewHandler(listEnvs, upsertEnv, deleteEnv, listSecrets, upsertSecret, deleteSecret, declaredRequirements)
}

func NewJobsHandler(listByTicket *listbyticket.UseCase) *JobsHandler {
	return jobspkg.NewHandler(listByTicket)
}

func NewAuthHandler(
	auth output.AuthProvider,
	signup *signup.UseCase,
	signin *signin.UseCase,
	listOrganizations *listorganizations.UseCase,
	sendOTP *sendotp.UseCase,
	verifyOTP *verifyotp.UseCase,
) *AuthHandler {
	return authpkg.NewHandler(auth, signup, signin, listOrganizations, sendOTP, verifyOTP)
}

func NewProjectsHandler(
	cp *createproject.UseCase,
	cfb *createfrombacklog.UseCase,
	lp *listprojects.UseCase,
	gp *getproject.UseCase,
	dp *deleteproject.UseCase,
) *ProjectsHandler {
	return projectspkg.NewHandler(cp, cfb, lp, gp, dp)
}

func NewCatalogHandler(
	listAgents *listagents.UseCase,
	getAgent *getagent.UseCase,
	createAgent *createagent.UseCase,
	updateAgent *updateagent.UseCase,
	deleteAgent *deleteagent.UseCase,
	linkAgentSkill *linkagentskill.UseCase,
	unlinkAgentSkill *unlinkagentskill.UseCase,
	listSkills *listskills.UseCase,
	getSkill *getskill.UseCase,
	createSkill *createskill.UseCase,
	updateSkill *updateskill.UseCase,
	deleteSkill *deleteskill.UseCase,
	listDirectives *listorgdirectives.UseCase,
	getDirective *getdirective.UseCase,
	createDirective *createdirective.UseCase,
	updateDirective *updatedirective.UseCase,
	deleteDirective *deletedirective.UseCase,
) *CatalogHandler {
	return catalogpkg.NewHandler(
		listAgents, getAgent, createAgent, updateAgent, deleteAgent,
		linkAgentSkill, unlinkAgentSkill,
		listSkills, getSkill, createSkill, updateSkill, deleteSkill,
		listDirectives, getDirective, createDirective, updateDirective, deleteDirective,
	)
}

func NewTicketsHandler(
	lt *listtrackers.UseCase,
	gt *gettracker.UseCase,
	dt *deletetracker.UseCase,
	ct *createticket.UseCase,
	getT *getticket.UseCase,
	listT *listtickets.UseCase,
	updT *updateticket.UseCase,
	delT *deleteticket.UseCase,
	ticketMove ticketmove.TicketMoveService,
	al *addlabel.UseCase,
	rl *removelabel.UseCase,
	ll *listlabels.UseCase,
	ar *addrelation.UseCase,
	rr *removerelation.UseCase,
	lr *listrelations.UseCase,
	cth *createthread.UseCase,
	lth *listthreads.UseCase,
	cm *createmessage.UseCase,
	lm *listmessages.UseCase,
	le *listevents.UseCase,
	enf output.PermissionEnforcer,
	trackerRepo output.TicketTrackerRepository,
	ticketRepo output.TicketRepository,
) *TicketsHandler {
	return ticketspkg.NewHandler(lt, gt, dt, ct, getT, listT, updT, delT, ticketMove, al, rl, ll, ar, rr, lr, cth, lth, cm, lm, le, enf, trackerRepo, ticketRepo)
}

func AuthMiddleware(provider output.AuthProvider) func(http.Handler) http.Handler {
	return middleware.Auth(provider)
}

func OrganizationMiddleware(orgs output.OrganizationRepository) func(http.Handler) http.Handler {
	return middleware.Organization(orgs)
}

func NewWebhooksHandler(
	githubWebhookSecret string,
	installEvent *installationevent.UseCase,
	prEvent *pullrequestevent.UseCase,
	prReviewEvent *pullrequestreviewevent.UseCase,
	prReviewCommentEvent *pullrequestreviewcommentevent.UseCase,
	issueCommentEvt *issuecommentevent.UseCase,
	pushEvt *pushevent.UseCase,
) *WebhooksHandler {
	return webhookspkg.NewHandler(
		githubWebhookSecret,
		installEvent,
		prEvent,
		prReviewEvent,
		prReviewCommentEvent,
		issueCommentEvt,
		pushEvt,
	)
}

func NewIntegrationsHandler(
	start *startinstall.UseCase,
	complete *completeinstall.UseCase,
	successRedirectURL string,
) *IntegrationsHandler {
	return integrationspkg.NewHandler(start, complete, successRedirectURL)
}

// UserOAuthDeps is a thin alias so callers outside this package can
// construct the plan-07 dependency group without importing the handler
// package directly.
type UserOAuthDeps = integrationspkg.UserOAuthDeps

// NewUserOAuthDeps bundles the plan-07 use cases. Pass the zero value for
// any unused component; WithUserOAuth will skip registering the matching
// route if the dependency is nil.
func NewUserOAuthDeps(
	start *startuseroauth.UseCase,
	complete *completeuseroauth.UseCase,
	listInsts *listuserinstallations.UseCase,
	listRepos *listinstallationrepositories.UseCase,
	linkRepo *linkrepository.UseCase,
	unlinkRepo *unlinkrepository.UseCase,
	listLinks *listrepositorylinks.UseCase,
	oauthCallbackRedirectURL string,
) UserOAuthDeps {
	return UserOAuthDeps{
		Start:                        start,
		Complete:                     complete,
		ListUserInstallations:        listInsts,
		ListInstallationRepositories: listRepos,
		LinkRepository:               linkRepo,
		UnlinkRepository:             unlinkRepo,
		ListRepositoryLinks:          listLinks,
		OAuthCallbackRedirectURL:     oauthCallbackRedirectURL,
	}
}

func NewOrganizationsHandler(
	createOrg *createorganization.UseCase,
	getOrg *getorganization.UseCase,
	updateOrg *updateorganization.UseCase,
	deleteOrg *deleteorganization.UseCase,
	listMembers *listorganizationmembers.UseCase,
	listInvites *listinvites.UseCase,
	createInvite *createinvite.UseCase,
	previewInvite *previewinvite.UseCase,
	cancelInvite *cancelinvite.UseCase,
	acceptInvite *acceptinvite.UseCase,
	updateMember *updateorganizationmember.UseCase,
	removeMember *removeorganizationmember.UseCase,
) *OrganizationsHandler {
	return orgspkg.NewHandler(createOrg, getOrg, updateOrg, deleteOrg,
		listMembers, listInvites, createInvite, previewInvite, cancelInvite, acceptInvite, updateMember, removeMember)
}

func NewProjectMembersHandler(
	listPM *listprojectmembers.UseCase,
	addPM *addprojectmember.UseCase,
	updatePM *updateprojectmember.UseCase,
	removePM *removeprojectmember.UseCase,
) *ProjectMembersHandler {
	return projectmemberspkg.NewHandler(listPM, addPM, updatePM, removePM)
}

func NewRolesHandler(
	listOrgRoles *listorganizationroles.UseCase,
	listPrjRoles *listprojectroles.UseCase,
) *RolesHandler {
	return rolespkg.NewHandler(listOrgRoles, listPrjRoles)
}

// NewRepositoriesHandler wires the repository initialization and template
// marketplace handler.
func NewRepositoriesHandler(
	initializeRepo *initializerepo.UseCase,
	templates output.TemplateRepository,
) *RepositoriesHandler {
	return repositoriespkg.NewHandler(initializeRepo, templates)
}

func NewBacklogHandler(uc *generatebacklog.UseCase) *BacklogHandler {
	return backlogpkg.NewHandler(uc)
}

// PermissionMiddleware returns closures that match the routes.go signature.
func PermissionMiddleware(enforcer output.PermissionEnforcer) (func(resource, action string) func(http.HandlerFunc) http.HandlerFunc, func(resource, action string) func(http.HandlerFunc) http.HandlerFunc) {
	requirePerm := func(resource, action string) func(http.HandlerFunc) http.HandlerFunc {
		return middleware.RequirePermission(enforcer, resource, action)
	}
	requirePrjPerm := func(resource, action string) func(http.HandlerFunc) http.HandlerFunc {
		return middleware.RequireProjectPermission(enforcer, resource, action)
	}
	return requirePerm, requirePrjPerm
}
