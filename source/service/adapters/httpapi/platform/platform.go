package platform

import (
	"net/http"

	authpkg "naokiagents/service/adapters/httpapi/platform/handlers/auth"
	integrationspkg "naokiagents/service/adapters/httpapi/platform/handlers/integrations"
	jobspkg "naokiagents/service/adapters/httpapi/platform/handlers/jobs"
	projectruntimepkg "naokiagents/service/adapters/httpapi/platform/handlers/projectruntime"
	projectspkg "naokiagents/service/adapters/httpapi/platform/handlers/projects"
	ticketspkg "naokiagents/service/adapters/httpapi/platform/handlers/tickets"
	webhookspkg "naokiagents/service/adapters/httpapi/platform/handlers/webhooks"
	"naokiagents/service/adapters/httpapi/platform/internal/middleware"
	listorganizations "naokiagents/service/core/application/usecases/organizations/list"
	loginaccount "naokiagents/service/core/application/usecases/identity/login"
	registeraccount "naokiagents/service/core/application/usecases/identity/register"
	sendotp "naokiagents/service/core/application/usecases/identity/sendotp"
	verifyotp "naokiagents/service/core/application/usecases/identity/verifyotp"
	completeinstall "naokiagents/service/core/application/usecases/vcs/installations/complete"
	completeuseroauth "naokiagents/service/core/application/usecases/vcs/oauth/complete"
	linkrepository "naokiagents/service/core/application/usecases/vcs/repositories/link"
	listinstallationrepositories "naokiagents/service/core/application/usecases/vcs/repositories/list_installation"
	listrepositorylinks "naokiagents/service/core/application/usecases/vcs/repositories/list_links"
	listuserinstallations "naokiagents/service/core/application/usecases/vcs/installations/list"
	startinstall "naokiagents/service/core/application/usecases/vcs/installations/start"
	startuseroauth "naokiagents/service/core/application/usecases/vcs/oauth/start"
	installationevent "naokiagents/service/core/application/usecases/vcs/webhooks/installation"
	issuecommentevent "naokiagents/service/core/application/usecases/vcs/webhooks/issuecomment"
	pullrequestevent "naokiagents/service/core/application/usecases/vcs/webhooks/pullrequest"
	pullrequestreviewcommentevent "naokiagents/service/core/application/usecases/vcs/webhooks/prreviewcomment"
	pullrequestreviewevent "naokiagents/service/core/application/usecases/vcs/webhooks/prreview"
	pushevent "naokiagents/service/core/application/usecases/vcs/webhooks/push"
	listbyticket "naokiagents/service/core/application/usecases/orchestrator/listbyticket"
	createproject "naokiagents/service/core/application/usecases/projects/create"
	declaredreqs "naokiagents/service/core/application/services/projects"
	deleteproject "naokiagents/service/core/application/usecases/projects/delete"
	adddirectives "naokiagents/service/core/application/usecases/projects/directives/add"
	listdirectives "naokiagents/service/core/application/usecases/projects/directives/list"
	removedirectives "naokiagents/service/core/application/usecases/projects/directives/remove"
	envsdelete "naokiagents/service/core/application/usecases/projects/envs/delete"
	envslist "naokiagents/service/core/application/usecases/projects/envs/list"
	envsupsert "naokiagents/service/core/application/usecases/projects/envs/upsert"
	getproject "naokiagents/service/core/application/usecases/projects/get"
	listprojects "naokiagents/service/core/application/usecases/projects/list"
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
	transitionticket "naokiagents/service/core/application/services/tickets"
	updateticket "naokiagents/service/core/application/usecases/tickets/update"
	deletetracker "naokiagents/service/core/application/usecases/tickets/trackers/delete"
	gettracker "naokiagents/service/core/application/usecases/tickets/trackers/get"
	listtrackers "naokiagents/service/core/application/usecases/tickets/trackers/list"
	"naokiagents/service/core/ports/output"
)

type AuthHandler = authpkg.Handler
type ProjectsHandler = projectspkg.Handler
type ProjectRuntimeHandler = projectruntimepkg.Handler
type TicketsHandler = ticketspkg.Handler
type WebhooksHandler = webhookspkg.Handler
type IntegrationsHandler = integrationspkg.Handler
type JobsHandler = jobspkg.Handler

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

// NewJobsHandler wires the jobs handler.
func NewJobsHandler(listByTicket *listbyticket.UseCase) *JobsHandler {
	return jobspkg.NewHandler(listByTicket)
}

func NewAuthHandler(
	auth output.AuthProvider,
	register *registeraccount.UseCase,
	login *loginaccount.UseCase,
	listOrganizations *listorganizations.UseCase,
	sendOTP *sendotp.UseCase,
	verifyOTP *verifyotp.UseCase,
) *AuthHandler {
	return authpkg.NewHandler(auth, register, login, listOrganizations, sendOTP, verifyOTP)
}

func NewProjectsHandler(
	cp *createproject.UseCase,
	lp *listprojects.UseCase,
	gp *getproject.UseCase,
	dp *deleteproject.UseCase,
	ad *adddirectives.UseCase,
	ld *listdirectives.UseCase,
	rd *removedirectives.UseCase,
) *ProjectsHandler {
	return projectspkg.NewHandler(cp, lp, gp, dp, ad, ld, rd)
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
	transT transitionticket.Service,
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
) *TicketsHandler {
	return ticketspkg.NewHandler(lt, gt, dt, ct, getT, listT, updT, delT, transT, al, rl, ll, ar, rr, lr, cth, lth, cm, lm)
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
	listLinks *listrepositorylinks.UseCase,
	oauthCallbackRedirectURL string,
) UserOAuthDeps {
	return UserOAuthDeps{
		Start:                        start,
		Complete:                     complete,
		ListUserInstallations:        listInsts,
		ListInstallationRepositories: listRepos,
		LinkRepository:               linkRepo,
		ListRepositoryLinks:          listLinks,
		OAuthCallbackRedirectURL:     oauthCallbackRedirectURL,
	}
}
