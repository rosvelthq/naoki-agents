package platform

import (
	"net/http"

	authpkg "naokiagents/service/adapters/httpapi/platform/handlers/auth"
	backlogpkg "naokiagents/service/adapters/httpapi/platform/handlers/backlog"
	catalogpkg "naokiagents/service/adapters/httpapi/platform/handlers/catalog"
	chatpkg "naokiagents/service/adapters/httpapi/platform/handlers/chat"
	integrationspkg "naokiagents/service/adapters/httpapi/platform/handlers/integrations"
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
	sendchatmessage "naokiagents/service/core/application/usecases/chat/capabilities/messages/send"
	archiveconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/archive"
	createconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/create"
	getconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/get"
	listconversations "naokiagents/service/core/application/usecases/chat/resources/conversations/list"
	updateconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/update"
	getchatmessage "naokiagents/service/core/application/usecases/chat/resources/messages/get"
	listchatmessages "naokiagents/service/core/application/usecases/chat/resources/messages/list"
	signin "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signin"
	signup "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signup"
	sendotp "naokiagents/service/core/application/usecases/identity/capabilities/otp/send"
	verifyotp "naokiagents/service/core/application/usecases/identity/capabilities/otp/verify"
	acceptinvite "naokiagents/service/core/application/usecases/organizations/capabilities/invites/accept"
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
	cancelinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/cancel"
	createinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/create"
	listinvites "naokiagents/service/core/application/usecases/organizations/resources/invites/list"
	previewinvite "naokiagents/service/core/application/usecases/organizations/resources/invites/preview"
	listorganizationmembers "naokiagents/service/core/application/usecases/organizations/resources/members/list"
	removeorganizationmember "naokiagents/service/core/application/usecases/organizations/resources/members/remove"
	updateorganizationmember "naokiagents/service/core/application/usecases/organizations/resources/members/update"
	createorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/create"
	deleteorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/delete"
	getorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/get"
	listorganizations "naokiagents/service/core/application/usecases/organizations/resources/organizations/list"
	updateorganization "naokiagents/service/core/application/usecases/organizations/resources/organizations/update"
	listorganizationroles "naokiagents/service/core/application/usecases/organizations/resources/roles/list"
	createskill "naokiagents/service/core/application/usecases/organizations/resources/skills/create"
	deleteskill "naokiagents/service/core/application/usecases/organizations/resources/skills/delete"
	getskill "naokiagents/service/core/application/usecases/organizations/resources/skills/get"
	listskills "naokiagents/service/core/application/usecases/organizations/resources/skills/list"
	updateskill "naokiagents/service/core/application/usecases/organizations/resources/skills/update"
	createbacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/create"
	generatebacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/generate"
	listactivejobs "naokiagents/service/core/application/usecases/projects/capabilities/jobs/listactive"
	envsdelete "naokiagents/service/core/application/usecases/projects/resources/envs/delete"
	envslist "naokiagents/service/core/application/usecases/projects/resources/envs/list"
	envsupsert "naokiagents/service/core/application/usecases/projects/resources/envs/upsert"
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
	secretsdelete "naokiagents/service/core/application/usecases/projects/resources/secrets/delete"
	secretslist "naokiagents/service/core/application/usecases/projects/resources/secrets/list"
	secretsupsert "naokiagents/service/core/application/usecases/projects/resources/secrets/upsert"
	listevents "naokiagents/service/core/application/usecases/tickets/resources/events/list"
	addlabel "naokiagents/service/core/application/usecases/tickets/resources/labels/add"
	listlabels "naokiagents/service/core/application/usecases/tickets/resources/labels/list"
	removelabel "naokiagents/service/core/application/usecases/tickets/resources/labels/remove"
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
	completeinstall "naokiagents/service/core/application/usecases/vcs/capabilities/installations/complete"
	startinstall "naokiagents/service/core/application/usecases/vcs/capabilities/installations/start"
	completeoauth "naokiagents/service/core/application/usecases/vcs/capabilities/oauth/complete"
	startoauth "naokiagents/service/core/application/usecases/vcs/capabilities/oauth/start"
	installationwebhook "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/installation"
	mergecommentwebhook "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/mergecomment"
	mergerequestwebhook "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/mergerequest"
	mergereviewwebhook "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/mergereview"
	pushwebhook "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/push"
	listinstallations "naokiagents/service/core/application/usecases/vcs/resources/installations/list"
	createlink "naokiagents/service/core/application/usecases/vcs/resources/links/create"
	deletelink "naokiagents/service/core/application/usecases/vcs/resources/links/delete"
	listrepolinks "naokiagents/service/core/application/usecases/vcs/resources/links/list"
	initializerepo "naokiagents/service/core/application/usecases/vcs/resources/repositories/initialize"
	listforinstallation "naokiagents/service/core/application/usecases/vcs/resources/repositories/listforinstallation"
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
type RepositoriesHandler = repositoriespkg.Handler
type CatalogHandler = catalogpkg.Handler
type ChatHandler = chatpkg.Handler

func NewChatHandler(
	createConversation *createconversation.UseCase,
	getConversation *getconversation.UseCase,
	listConversations *listconversations.UseCase,
	updateConversation *updateconversation.UseCase,
	archiveConversation *archiveconversation.UseCase,
	listMessages *listchatmessages.UseCase,
	getMessage *getchatmessage.UseCase,
	sendMessage *sendchatmessage.UseCase,
) *ChatHandler {
	return chatpkg.NewHandler(
		createConversation, getConversation, listConversations, updateConversation, archiveConversation,
		listMessages, getMessage, sendMessage,
	)
}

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
	cfb *createbacklog.UseCase,
	lp *listprojects.UseCase,
	gp *getproject.UseCase,
	up *updateproject.UseCase,
	dp *deleteproject.UseCase,
	laj *listactivejobs.UseCase,
) *ProjectsHandler {
	return projectspkg.NewHandler(cp, cfb, lp, gp, up, dp, laj)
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
	installEvent *installationwebhook.UseCase,
	prEvent *mergerequestwebhook.UseCase,
	prReviewEvent *mergereviewwebhook.UseCase,
	prReviewCommentEvent *mergecommentwebhook.UseCase,
	pushEvt *pushwebhook.UseCase,
) *WebhooksHandler {
	return webhookspkg.NewHandler(
		githubWebhookSecret,
		installEvent,
		prEvent,
		prReviewEvent,
		prReviewCommentEvent,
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
	start *startoauth.UseCase,
	complete *completeoauth.UseCase,
	listInsts *listinstallations.UseCase,
	listRepos *listforinstallation.UseCase,
	linkRepo *createlink.UseCase,
	unlinkRepo *deletelink.UseCase,
	listLinks *listrepolinks.UseCase,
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
