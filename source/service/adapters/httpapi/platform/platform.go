package platform

import (
	"net/http"

	agenticpkg "naokiagents/service/adapters/httpapi/platform/handlers/agentic"
	authpkg "naokiagents/service/adapters/httpapi/platform/handlers/auth"
	backlogpkg "naokiagents/service/adapters/httpapi/platform/handlers/backlog"
	billingpkg "naokiagents/service/adapters/httpapi/platform/handlers/billing"
	catalogpkg "naokiagents/service/adapters/httpapi/platform/handlers/catalog"
	chatpkg "naokiagents/service/adapters/httpapi/platform/handlers/chat"
	environmentspkg "naokiagents/service/adapters/httpapi/platform/handlers/environments"
	integrationspkg "naokiagents/service/adapters/httpapi/platform/handlers/integrations"
	internalopspkg "naokiagents/service/adapters/httpapi/platform/handlers/internalops"
	llmcredentialspkg "naokiagents/service/adapters/httpapi/platform/handlers/llmcredentials"
	llmmodelspkg "naokiagents/service/adapters/httpapi/platform/handlers/llmmodels"
	llmspendlimitspkg "naokiagents/service/adapters/httpapi/platform/handlers/llmspendlimits"
	memoryorgpkg "naokiagents/service/adapters/httpapi/platform/handlers/memoryorg"
	memoryprofilepkg "naokiagents/service/adapters/httpapi/platform/handlers/memoryprofile"
	orgspkg "naokiagents/service/adapters/httpapi/platform/handlers/organizations"
	projectmemberspkg "naokiagents/service/adapters/httpapi/platform/handlers/projectmembers"
	projectruntimepkg "naokiagents/service/adapters/httpapi/platform/handlers/projectruntime"
	projectspkg "naokiagents/service/adapters/httpapi/platform/handlers/projects"
	repositoriespkg "naokiagents/service/adapters/httpapi/platform/handlers/repositories"
	rolespkg "naokiagents/service/adapters/httpapi/platform/handlers/roles"
	sessionspkg "naokiagents/service/adapters/httpapi/platform/handlers/sessions"
	supabaseintegrationspkg "naokiagents/service/adapters/httpapi/platform/handlers/supabaseintegrations"
	threadsv2pkg "naokiagents/service/adapters/httpapi/platform/handlers/threadsv2"
	ticketspkg "naokiagents/service/adapters/httpapi/platform/handlers/tickets"
	webhookspkg "naokiagents/service/adapters/httpapi/platform/handlers/webhooks"
	"naokiagents/service/adapters/httpapi/platform/internal/middleware"
	"naokiagents/service/core/application/interfaces"
	checkoutwebhook "naokiagents/service/core/application/usecases/billing/capabilities/webhooks/checkout"
	subscriptionwebhook "naokiagents/service/core/application/usecases/billing/capabilities/webhooks/subscription"
	listplans "naokiagents/service/core/application/usecases/billing/resources/plans/list"
	signin "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signin"
	signup "naokiagents/service/core/application/usecases/identity/capabilities/authentication/signup"
	sendotp "naokiagents/service/core/application/usecases/identity/capabilities/otp/send"
	verifyotp "naokiagents/service/core/application/usecases/identity/capabilities/otp/verify"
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
	generatebacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/generate"
	listprojectroles "naokiagents/service/core/application/usecases/projects/resources/roles/list"
	slackdisconnect "naokiagents/service/core/application/usecases/slack/disconnect"
	completeslack "naokiagents/service/core/application/usecases/slack/oauth/complete"
	startslack "naokiagents/service/core/application/usecases/slack/oauth/start"
	slackstatus "naokiagents/service/core/application/usecases/slack/status"
	completeinstall "naokiagents/service/core/application/usecases/vcs/capabilities/installations/complete"
	startinstall "naokiagents/service/core/application/usecases/vcs/capabilities/installations/start"
	completeoauth "naokiagents/service/core/application/usecases/vcs/capabilities/oauth/complete"
	startoauth "naokiagents/service/core/application/usecases/vcs/capabilities/oauth/start"
	installationwebhook "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/installation"
	mergecommentwebhook "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/mergecomment"
	mergerequestwebhook "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/mergerequest"
	mergereviewwebhook "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/mergereview"
	pushwebhook "naokiagents/service/core/application/usecases/vcs/capabilities/webhooks/push"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
	"naokiagents/services/ecosystem"
)

type BacklogHandler = backlogpkg.Handler
type AuthHandler = authpkg.Handler
type OrganizationsHandler = orgspkg.Handler
type ProjectMembersHandler = projectmemberspkg.Handler
type ProjectsHandler = projectspkg.Handler
type ProjectRuntimeHandler = projectruntimepkg.Handler
type RolesHandler = rolespkg.Handler
type TicketsHandler = ticketspkg.Handler
type EnvironmentsHandler = environmentspkg.Handler
type WebhooksHandler = webhookspkg.Handler
type IntegrationsHandler = integrationspkg.Handler
type RepositoriesHandler = repositoriespkg.Handler
type CatalogHandler = catalogpkg.Handler
type ChatHandler = chatpkg.Handler
type SessionsHandler = sessionspkg.Handler
type AgenticHandler = agenticpkg.Handler
type ThreadsV2Handler = threadsv2pkg.Handler
type ThreadsV2Conversations = threadsv2pkg.Conversations
type BillingHandler = billingpkg.Handler
type SupabaseIntegrationsHandler = supabaseintegrationspkg.Handler
type SupabaseIntegrationsDeps = supabaseintegrationspkg.Dependencies
type InternalOperationsHandler = internalopspkg.Handler
type InternalReloadFunc = internalopspkg.ReloadFunc
type MemoryProfileHandler = memoryprofilepkg.Handler
type MemoryOrgHandler = memoryorgpkg.Handler
type LLMCredentialsHandler = llmcredentialspkg.Handler

type LLMModelsHandler = llmmodelspkg.Handler
type LLMSpendLimitsHandler = llmspendlimitspkg.Handler

func NewLLMModelsHandler(list *listllmmodels.UseCase, update *updatellmmodels.UseCase, reset *resetllmmodels.UseCase) *LLMModelsHandler {
	return llmmodelspkg.NewHandler(list, update, reset)
}
func NewLLMSpendLimitsHandler(get *getllmspendlimits.UseCase, update *updatellmspendlimits.UseCase) *LLMSpendLimitsHandler {
	return llmspendlimitspkg.NewHandler(get, update)
}

func NewLLMCredentialsHandler(create *createllmcredential.UseCase, list *listllmcredentials.UseCase, delete *deletellmcredential.UseCase, verify *verifyllmcredential.UseCase) *LLMCredentialsHandler {
	return llmcredentialspkg.NewHandler(create, list, delete, verify)
}

// NewMemoryProfileHandler serves /v1/me/memory (account tier).
func NewMemoryProfileHandler(svc interfaces.UserMemoryService) *MemoryProfileHandler {
	return memoryprofilepkg.NewHandler(svc)
}

// NewMemoryOrgHandler serves /v1/memory (organization tier).
func NewMemoryOrgHandler(svc interfaces.OrgMemoryService) *MemoryOrgHandler {
	return memoryorgpkg.NewHandler(svc)
}

func NewInternalOperationsHandler(reloader internalopspkg.Reloader, secret string) *InternalOperationsHandler {
	return internalopspkg.NewHandler(reloader, secret)
}

func NewSupabaseIntegrationsHandler(deps SupabaseIntegrationsDeps) *SupabaseIntegrationsHandler {
	return supabaseintegrationspkg.NewHandler(deps)
}

func NewChatHandler() *ChatHandler {
	return chatpkg.NewHandler()
}

func NewSessionsHandler() *SessionsHandler {
	return sessionspkg.NewHandler()
}

func NewAgenticHandler() *AgenticHandler {
	return agenticpkg.NewHandler()
}

// NewThreadsV2Handler wires the /v2 thread handlers to the conversations
// service, the account lookup and the request logger.
func NewThreadsV2Handler(conv ThreadsV2Conversations, accounts threadsv2pkg.Accounts, logger output.Logger) *ThreadsV2Handler {
	return threadsv2pkg.NewHandler(conv, accounts, logger)
}

func NewBillingHandler(
	listPlans *listplans.UseCase,
	checkoutWebhook *checkoutwebhook.UseCase,
	subscriptionWebhook *subscriptionwebhook.UseCase,
	stripeWebhookSecret string,
) *BillingHandler {
	return billingpkg.NewHandler(listPlans, checkoutWebhook, subscriptionWebhook, stripeWebhookSecret)
}

func NewProjectRuntimeHandler() *ProjectRuntimeHandler {
	return projectruntimepkg.NewHandler()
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

func NewProjectsHandler() *ProjectsHandler {
	return projectspkg.NewHandler()
}

func NewCatalogHandler() *CatalogHandler {
	return catalogpkg.NewHandler()
}

func NewTicketsHandler() *TicketsHandler {
	return ticketspkg.NewHandler()
}

func NewEnvironmentsHandler(environmentDomain, publicBaseURL string, auth output.AuthProvider, container *di.Container, routing output.EnvironmentRoutingReader, terminals interface {
	ecosystem.OpensTerminals
	Declaration() ecosystem.Declaration
}, logger output.Logger, sessionSecret string) *EnvironmentsHandler {
	return environmentspkg.NewHandler(environmentspkg.ProxyConfig{EnvironmentDomain: environmentDomain}, publicBaseURL, auth, container, routing).WithTerminal(terminals, logger, sessionSecret)
}

func AuthMiddleware(provider output.AuthProvider) func(http.Handler) http.Handler {
	return middleware.Auth(provider)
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
	oauthCallbackRedirectURL string,
) UserOAuthDeps {
	return UserOAuthDeps{
		Start:                    start,
		Complete:                 complete,
		OAuthCallbackRedirectURL: oauthCallbackRedirectURL,
	}
}

// SlackDeps is a thin alias so callers can bundle the Slack use cases without
// importing the handler package directly.
type SlackDeps = integrationspkg.SlackDeps

// NewSlackDeps bundles the Slack OAuth use cases. Nil components disable the
// matching endpoint.
func NewSlackDeps(
	start *startslack.UseCase,
	complete *completeslack.UseCase,
	status *slackstatus.UseCase,
	disconnect *slackdisconnect.UseCase,
	callbackRedirectURL string,
) SlackDeps {
	return SlackDeps{
		Start:               start,
		Complete:            complete,
		Status:              status,
		Disconnect:          disconnect,
		CallbackRedirectURL: callbackRedirectURL,
	}
}

func NewOrganizationsHandler(
	createOrg *createorganization.UseCase,
	orgs output.OrganizationRepository,
) *OrganizationsHandler {
	return orgspkg.NewHandler(createOrg, orgs)
}

func NewProjectMembersHandler() *ProjectMembersHandler {
	return projectmemberspkg.NewHandler()
}

func NewRolesHandler(
	listOrgRoles *listorganizationroles.UseCase,
	listPrjRoles *listprojectroles.UseCase,
) *RolesHandler {
	return rolespkg.NewHandler(listOrgRoles, listPrjRoles)
}

// NewRepositoriesHandler wires the repository initialization and template
// marketplace handler.
func NewRepositoriesHandler(templates output.TemplateRepository, vcsReady bool) *RepositoriesHandler {
	return repositoriespkg.NewHandler(templates, vcsReady)
}

func NewBacklogHandler(uc *generatebacklog.UseCase) *BacklogHandler {
	return backlogpkg.NewHandler(uc)
}

// PermissionMiddleware returns closures that match the routes.go signature.
func PermissionMiddleware() (func(resource, action string) func(http.HandlerFunc) http.HandlerFunc, func(resource, action string) func(http.HandlerFunc) http.HandlerFunc) {
	requirePerm := func(resource, action string) func(http.HandlerFunc) http.HandlerFunc {
		return middleware.RequirePermission(resource, action)
	}
	requirePrjPerm := func(resource, action string) func(http.HandlerFunc) http.HandlerFunc {
		return middleware.RequireProjectPermission(resource, action)
	}
	return requirePerm, requirePrjPerm
}
