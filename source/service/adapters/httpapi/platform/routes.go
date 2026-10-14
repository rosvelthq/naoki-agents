package platform

import (
	"net/http"

	llmcredentialhandlers "naokiagents/service/adapters/httpapi/platform/handlers/llmcredentials"
	llmmodelhandlers "naokiagents/service/adapters/httpapi/platform/handlers/llmmodels"
	llmspendlimithandlers "naokiagents/service/adapters/httpapi/platform/handlers/llmspendlimits"

	"naokiagents/service/adapters/httpapi/platform/internal/buildmeta"
	"naokiagents/service/adapters/httpapi/platform/internal/httputil"
	"naokiagents/service/adapters/httpapi/platform/internal/middleware"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

// AuthRoutes controls optional password auth HTTP endpoints (see INTERNAL__AUTH__* env vars).
type AuthRoutes struct {
	SignupEnabled        bool
	PasswordLoginEnabled bool
}

// RegisterRoutes sets up all routes on the given mux. jobsH may be nil
// when the evaluation worker is disabled — the route is simply skipped. The
// memory handlers may be nil too, when memory is not wired.
func RegisterRoutes(mux *http.ServeMux, container *di.Container, orgs output.OrganizationRepository, backlogH *BacklogHandler, authH *AuthHandler, authRoutes AuthRoutes, projectsH *ProjectsHandler, projectRuntimeH *ProjectRuntimeHandler, ticketsH *TicketsHandler, environmentsH *EnvironmentsHandler, webhooksH *WebhooksHandler, integrationsH *IntegrationsHandler, supabaseH *SupabaseIntegrationsHandler, repositoriesH *RepositoriesHandler, orgsH *OrganizationsHandler, prjMembersH *ProjectMembersHandler, rolesH *RolesHandler, catalogH *CatalogHandler, chatH *ChatHandler, sessionsH *SessionsHandler, agenticH *AgenticHandler, avatarsH *AvatarsHandler, orgStorageH *OrgStorageHandler, billingH *BillingHandler, authMw func(http.Handler) http.Handler, requirePerm, requirePrjPerm func(resource, action string) func(http.HandlerFunc) http.HandlerFunc, internalH *InternalOperationsHandler, memoryProfileH *MemoryProfileHandler, memoryOrgH *MemoryOrgHandler, llmCredentialsH *llmcredentialhandlers.Handler, llmModelsH *llmmodelhandlers.Handler, llmSpendLimits ...*llmspendlimithandlers.Handler) {
	var llmSpendLimitsH *llmspendlimithandlers.Handler
	if len(llmSpendLimits) > 0 {
		llmSpendLimitsH = llmSpendLimits[0]
	}
	scopeMw := middleware.Scope(container)
	orgMw := middleware.Organization(orgs)
	inviteOrgMw := middleware.InviteOrganization(orgs)
	withOrg := func(h http.Handler) http.Handler { return scopeMw(orgMw(h)) }
	// Public routes
	mux.HandleFunc("GET /healthz", handleHealth)
	if internalH != nil {
		mux.HandleFunc("POST /internal/appvars/reload", internalH.ReloadAppvars)
		mux.HandleFunc("GET /internal/memory/proposals", internalH.MemoryProposals)
	}
	if backlogH != nil {
		mux.Handle("POST /v1/backlog/generate", middleware.Recovery()(http.HandlerFunc(backlogH.GenerateBacklog)))
	}
	if authRoutes.SignupEnabled {
		mux.HandleFunc("POST /v1/auth/signup", authH.Signup)
	}
	if authRoutes.PasswordLoginEnabled {
		mux.HandleFunc("POST /v1/auth/login", authH.Login)
	}
	mux.HandleFunc("POST /v1/auth/refresh", authH.Refresh)
	mux.HandleFunc("POST /v1/auth/otp", authH.SendOTP)
	mux.HandleFunc("POST /v1/auth/otp/verify", authH.VerifyOTP)

	if environmentsH != nil {
		mux.Handle("POST /v1/environments/{environmentId}/open", middleware.Recovery()(scopeMw(http.HandlerFunc(environmentsH.OpenEnvironment))))
	}
	// Webhook routes (public — providers authenticate via signature)
	if webhooksH != nil {
		mux.HandleFunc("POST /v1/webhooks/github", webhooksH.GitHub)
	}
	if billingH != nil {
		mux.HandleFunc("POST /v1/webhooks/stripe", billingH.Stripe)
	}

	// GitHub OAuth callback redirect (public — GitHub redirects here without
	// a Bearer token). Bounces to the frontend callback URL with query params.
	if integrationsH != nil && integrationsH.UserOAuthEnabled() {
		mux.HandleFunc("GET /v1/integrations/github/oauth/callback", integrationsH.RedirectGitHubOAuthCallback)
	}

	// Slack OAuth callback redirect (public — Slack redirects here without a
	// Bearer token). Bounces to the frontend callback URL with query params.
	if integrationsH != nil && integrationsH.SlackEnabled() {
		mux.HandleFunc("GET /v1/integrations/slack/oauth/callback", integrationsH.RedirectSlackOAuthCallback)
	}
	if supabaseH != nil && supabaseH.CallbackEnabled() {
		mux.HandleFunc("GET /v1/integrations/supabase/oauth/callback", supabaseH.RedirectCallback)
	}

	// MCP OAuth callback (public — the authorization server redirects here
	// without a Bearer token). Bounces to the workbench callback page.
	if projectRuntimeH != nil {
		mux.Handle("GET /v1/mcp/oauth/callback", middleware.Recovery()(http.HandlerFunc(projectRuntimeH.RedirectMcpOAuthCallback)))
	}

	// Invite token flows: Bearer auth, no X-Organization-Id (org from token via middleware).
	mux.Handle("GET /v1/invites/{token}/preview", middleware.Recovery()(authMw(scopeMw(inviteOrgMw(http.HandlerFunc(orgsH.PreviewInvitation))))))
	mux.Handle("POST /v1/invites/{token}/accept", middleware.Recovery()(authMw(scopeMw(inviteOrgMw(http.HandlerFunc(orgsH.AcceptInvite))))))

	// Protected routes
	protected := http.NewServeMux()
	protected.HandleFunc("POST /v1/auth/logout", authH.Logout)
	protected.HandleFunc("GET /v1/me/organizations", authH.ListMyOrganizations)

	// Account avatar (auth tier — owner only, no X-Organization-Id, D-19).
	if avatarsH != nil {
		protected.HandleFunc("PUT /v1/me/avatar", avatarsH.Put)
		protected.HandleFunc("GET /v1/me/avatar", avatarsH.Get)
		protected.HandleFunc("DELETE /v1/me/avatar", avatarsH.Delete)
	}

	// How the account wants to be spoken to (auth tier like the avatar).
	if memoryProfileH != nil {
		protected.HandleFunc("GET /v1/me/memory", memoryProfileH.Get)
		protected.HandleFunc("PUT /v1/me/memory/profile", memoryProfileH.PutProfile)
		protected.HandleFunc("POST /v1/me/memory/notes", memoryProfileH.AddNote)
		protected.HandleFunc("DELETE /v1/me/memory/notes/{noteId}", memoryProfileH.DeleteNote)
	}

	// Organizations (auth-only — org is the resource being created/listed)
	protected.HandleFunc("POST /v1/organizations", orgsH.CreateOrganization)
	protected.HandleFunc("GET /v1/organizations/roles", rolesH.ListOrgRoles)
	protected.HandleFunc("GET /v1/projects/roles", rolesH.ListProjectRoles)

	// Template marketplace (auth-only, read-only).
	if repositoriesH != nil {
		protected.HandleFunc("GET /v1/templates", repositoriesH.ListTemplates)
		protected.HandleFunc("GET /v1/templates/{packageId}", repositoriesH.GetTemplate)
		protected.HandleFunc("GET /v1/templates/{packageId}/versions", repositoriesH.ListTemplateVersions)
	}

	if billingH != nil {
		protected.HandleFunc("GET /v1/billing/plans", billingH.ListPlans)
	}

	// GitHub App install start/callback stay on the auth-only mux, not orgMw.
	// Installations are global and hidden (plan-04); org membership must not gate this flow.
	// Registering these under orgProtected would require X-Organization-Id and break installs.
	if integrationsH != nil {
		if integrationsH.InstallEnabled() {
			protected.HandleFunc("POST /v1/integrations/github/install/start", integrationsH.StartGitHubInstall)
			protected.HandleFunc("GET /v1/integrations/github/install/callback", integrationsH.CompleteGitHubInstall)
		}

		// The GitHub OAuth (user) completion endpoint is auth-only, not
		// org-scoped: the workbench's callback page POSTs `code`+`state`
		// here with the caller's bearer, and the organization is recovered
		// from the signed state. GitHub itself redirects the browser to the
		// workbench page — never to this API path — so no raw browser
		// redirect ever reaches this route.
		if integrationsH.UserOAuthEnabled() {
			protected.HandleFunc("POST /v1/integrations/github/oauth/complete", integrationsH.CompleteGitHubUserOAuth)
		}

		// Slack OAuth completion is auth-only, org recovered from signed state —
		// same rationale as the GitHub OAuth completion above.
		if integrationsH.SlackEnabled() {
			protected.HandleFunc("POST /v1/integrations/slack/oauth/complete", integrationsH.CompleteSlackOAuth)
		}
	}
	if supabaseH != nil && supabaseH.Enabled() {
		protected.HandleFunc("POST /v1/integrations/supabase/oauth/complete", supabaseH.Complete)
	}

	// Org-scoped routes (organizations, projects, trackers, tickets, threads)
	orgProtected := http.NewServeMux()
	if llmCredentialsH != nil {
		orgProtected.HandleFunc("GET /v1/llm-credentials",
			requirePerm("llm_credentials", "read")(llmCredentialsH.List))
		orgProtected.HandleFunc("POST /v1/llm-credentials",
			requirePerm("llm_credentials", "manage")(llmCredentialsH.Create))
		orgProtected.HandleFunc("DELETE /v1/llm-credentials/{id}",
			requirePerm("llm_credentials", "manage")(llmCredentialsH.Delete))
		orgProtected.HandleFunc("POST /v1/llm-credentials/{id}/verify",
			requirePerm("llm_credentials", "manage")(llmCredentialsH.Verify))
	}
	if llmModelsH != nil {
		orgProtected.HandleFunc("GET /v1/llm-models",
			requirePerm("llm_models", "read")(llmModelsH.List))
		orgProtected.HandleFunc("PUT /v1/llm-models",
			requirePerm("llm_models", "manage")(llmModelsH.Update))
		orgProtected.HandleFunc("DELETE /v1/llm-models",
			requirePerm("llm_models", "manage")(llmModelsH.Reset))
	}
	if llmSpendLimitsH != nil {
		orgProtected.HandleFunc("GET /v1/llm-spend-limits", requirePerm("llm_spend_limits", "read")(llmSpendLimitsH.Get))
		orgProtected.HandleFunc("PUT /v1/llm-spend-limits", requirePerm("llm_spend_limits", "manage")(llmSpendLimitsH.Put))
	}

	// Organizations (org-scoped — get/update/delete the current org, identified by X-Organization-Id header)
	orgProtected.HandleFunc("GET /v1/organizations",
		requirePerm("organization", "read")(orgsH.GetOrganization))
	orgProtected.HandleFunc("PATCH /v1/organizations",
		requirePerm("organization", "update")(orgsH.UpdateOrganization))
	orgProtected.HandleFunc("DELETE /v1/organizations",
		requirePerm("organization", "delete")(orgsH.DeleteOrganization))
	orgProtected.HandleFunc("GET /v1/organization-settings",
		requirePerm("organization_settings", "read")(orgsH.GetRuntimeSettings))
	orgProtected.HandleFunc("PATCH /v1/organization-settings",
		requirePerm("organization_settings", "manage")(orgsH.UpdateRuntimeSettings))

	// Organization logo (org-scoped, D-18).
	if orgStorageH != nil {
		orgProtected.HandleFunc("PUT /v1/organizations/logo",
			requirePerm("organization", "update")(orgStorageH.PutLogo))
		orgProtected.HandleFunc("GET /v1/organizations/logo",
			requirePerm("organization", "read")(orgStorageH.GetLogo))
		orgProtected.HandleFunc("DELETE /v1/organizations/logo",
			requirePerm("organization", "update")(orgStorageH.DeleteLogo))

		// Agent avatar (org-scoped, D-17).
		orgProtected.HandleFunc("PUT /v1/agents/{agentId}/avatar",
			requirePerm("agents", "update")(orgStorageH.PutAgentAvatar))
		orgProtected.HandleFunc("GET /v1/agents/{agentId}/avatar",
			requirePerm("agents", "read")(orgStorageH.GetAgentAvatar))
		orgProtected.HandleFunc("DELETE /v1/agents/{agentId}/avatar",
			requirePerm("agents", "update")(orgStorageH.DeleteAgentAvatar))
	}

	// Organization members
	orgProtected.HandleFunc("GET /v1/organizations/members",
		requirePerm("members", "read")(orgsH.ListMembers))
	orgProtected.HandleFunc("GET /v1/organizations/members/invites",
		requirePerm("members", "read")(orgsH.ListInvitations))
	orgProtected.HandleFunc("POST /v1/organizations/members/invite",
		requirePerm("members", "invite")(orgsH.InviteMember))
	orgProtected.HandleFunc("DELETE /v1/organizations/members/invites/{inviteId}",
		requirePerm("members", "invite")(orgsH.CancelInvitation))
	orgProtected.HandleFunc("PATCH /v1/organizations/members/{accountId}",
		requirePerm("members", "change_role")(orgsH.UpdateMember))
	orgProtected.HandleFunc("DELETE /v1/organizations/members/{accountId}",
		requirePerm("members", "remove")(orgsH.RemoveMember))

	if billingH != nil {
		orgProtected.HandleFunc("GET /v1/billing/entitlements", billingH.GetEntitlements)
		orgProtected.HandleFunc("GET /v1/billing/subscription", middleware.RequireOwner(billingH.GetSubscription))
		orgProtected.HandleFunc("POST /v1/billing/checkout", middleware.RequireOwner(billingH.StartCheckout))
		orgProtected.HandleFunc("POST /v1/billing/portal", middleware.RequireOwner(billingH.StartPortal))
	}

	// Project members
	orgProtected.HandleFunc("GET /v1/projects/{projectId}/members",
		requirePrjPerm("members", "manage")(prjMembersH.ListMembers))
	orgProtected.HandleFunc("POST /v1/projects/{projectId}/members",
		requirePrjPerm("members", "manage")(prjMembersH.AddMember))
	orgProtected.HandleFunc("PATCH /v1/projects/{projectId}/members/{accountId}",
		requirePrjPerm("members", "manage")(prjMembersH.UpdateMember))
	orgProtected.HandleFunc("DELETE /v1/projects/{projectId}/members/{accountId}",
		requirePrjPerm("members", "manage")(prjMembersH.RemoveMember))

	// Projects
	orgProtected.HandleFunc("POST /v1/projects",
		requirePerm("projects", "create")(projectsH.CreateProject))
	orgProtected.HandleFunc("POST /v1/projects/from-backlog",
		requirePerm("projects", "create")(projectsH.CreateProjectFromBacklog))
	orgProtected.HandleFunc("GET /v1/projects", projectsH.ListProjects)
	orgProtected.HandleFunc("GET /v1/projects/{projectId}",
		requirePrjPerm("project", "read")(projectsH.GetProject))
	orgProtected.HandleFunc("PUT /v1/projects/{projectId}",
		requirePrjPerm("project", "update")(projectsH.UpdateProject))
	orgProtected.HandleFunc("DELETE /v1/projects/{projectId}",
		requirePrjPerm("project", "delete")(projectsH.DeleteProject))
	orgProtected.HandleFunc("GET /v1/projects/{projectId}/jobs/active",
		requirePrjPerm("project", "read")(projectsH.ListActiveJobs))

	// GitHub integration (OAuth-user, repo selection, repo→project links).
	// These sit on the org-protected mux because they are organization-scoped:
	// the OAuth *callback* stays on the auth-only mux (no X-Organization-Id
	// header on browser redirects) but everything else requires an organization header.
	if integrationsH != nil && integrationsH.UserOAuthEnabled() {
		orgProtected.HandleFunc("POST /v1/integrations/github/oauth/start", integrationsH.StartGitHubUserOAuth)
		orgProtected.HandleFunc("GET /v1/integrations/github/user/installations", integrationsH.ListUserInstallations)
		orgProtected.HandleFunc("GET /v1/integrations/github/user/installations/{installationId}/repositories", integrationsH.ListInstallationRepositories)
		orgProtected.HandleFunc("POST /v1/projects/{projectId}/repository-links",
			requirePrjPerm("project", "update")(integrationsH.LinkRepository))
		orgProtected.HandleFunc("GET /v1/projects/{projectId}/repository-links",
			requirePrjPerm("project", "read")(integrationsH.ListRepositoryLinks))
		orgProtected.HandleFunc("GET /v1/projects/{projectId}/repository-setups",
			requirePrjPerm("project", "read")(integrationsH.ListRepositorySetups))
		orgProtected.HandleFunc("POST /v1/projects/{projectId}/repository-setups/{setupId}/retry",
			requirePrjPerm("project", "update")(integrationsH.RetryRepositorySetup))
		orgProtected.HandleFunc("DELETE /v1/projects/{projectId}/repository-links/{linkId}",
			requirePrjPerm("project", "update")(integrationsH.UnlinkRepository))
		orgProtected.HandleFunc("GET /v1/projects/{projectId}/repository-links/{linkId}/branches",
			requirePrjPerm("project", "read")(integrationsH.ListRepositoryLinkBranches))
		orgProtected.HandleFunc("PATCH /v1/projects/{projectId}/repository-links/{linkId}/default-branch",
			requirePrjPerm("project", "update")(integrationsH.UpdateRepositoryLinkBranch))
		orgProtected.HandleFunc("POST /v1/projects/{projectId}/repository-links/{linkId}/evaluate",
			requirePrjPerm("project", "update")(integrationsH.EvaluateRepositoryLink))
	}

	// Slack integration (org-scoped connect / status / disconnect). Like the
	// GitHub OAuth start, the *callback* stays on the auth-only mux; everything
	// here requires an organization header. Org membership gates these (matching
	// the GitHub connect flow); the webhook is bound to the org in the state.
	if integrationsH != nil && integrationsH.SlackEnabled() {
		orgProtected.HandleFunc("POST /v1/integrations/slack/oauth/start", integrationsH.StartSlackOAuth)
		orgProtected.HandleFunc("GET /v1/integrations/slack/status", integrationsH.GetSlackStatus)
		orgProtected.HandleFunc("DELETE /v1/integrations/slack", integrationsH.DisconnectSlack)
	}
	if supabaseH != nil && supabaseH.Enabled() {
		orgProtected.HandleFunc("POST /v1/integrations/supabase/oauth/start",
			requirePerm("organization", "update")(supabaseH.Start))
		orgProtected.HandleFunc("GET /v1/integrations/supabase/connections",
			requirePerm("organization", "read")(supabaseH.ListConnections))
		orgProtected.HandleFunc("DELETE /v1/integrations/supabase/connections/{connectionId}",
			requirePerm("organization", "update")(supabaseH.Disconnect))
		orgProtected.HandleFunc("GET /v1/integrations/supabase/connections/{connectionId}/projects",
			requirePerm("projects", "read")(supabaseH.Discover))
		orgProtected.HandleFunc("POST /v1/projects/{projectId}/integrations/supabase",
			requirePrjPerm("project", "update")(supabaseH.Link))
		orgProtected.HandleFunc("GET /v1/projects/{projectId}/integrations",
			requirePrjPerm("project", "read")(supabaseH.ListLinks))
		orgProtected.HandleFunc("DELETE /v1/projects/{projectId}/integrations/{resourceId}",
			requirePrjPerm("project", "update")(supabaseH.Unlink))
		orgProtected.HandleFunc("PATCH /v1/projects/{projectId}/integrations/{resourceId}",
			requirePrjPerm("project", "update")(supabaseH.Rename))
		orgProtected.HandleFunc("GET /v1/projects/{projectId}/repositories/{repositoryId}/variable-references",
			requirePrjPerm("project", "read")(supabaseH.References))
	}

	// Repository initialization (optional — when VCS registry is configured).
	if repositoriesH != nil && repositoriesH.InitializeRepositoryEnabled() {
		orgProtected.HandleFunc("POST /v1/projects/{projectId}/repositories/initialize",
			requirePrjPerm("project", "update")(repositoriesH.Initialize))
	}

	// Organization catalog: agents, skills, directives
	if catalogH != nil {
		orgProtected.HandleFunc("GET /v1/agents",
			requirePerm("agents", "read")(catalogH.ListAgents))
		orgProtected.HandleFunc("POST /v1/agents",
			requirePerm("agents", "create")(catalogH.CreateAgent))
		orgProtected.HandleFunc("GET /v1/agents/{agentId}",
			requirePerm("agents", "read")(catalogH.GetAgent))
		orgProtected.HandleFunc("PATCH /v1/agents/{agentId}",
			requirePerm("agents", "update")(catalogH.UpdateAgent))
		orgProtected.HandleFunc("DELETE /v1/agents/{agentId}",
			requirePerm("agents", "delete")(catalogH.DeleteAgent))
		orgProtected.HandleFunc("POST /v1/agents/{agentId}/skills/{skillId}",
			requirePerm("agents", "update")(catalogH.LinkAgentSkill))
		orgProtected.HandleFunc("DELETE /v1/agents/{agentId}/skills/{skillId}",
			requirePerm("agents", "update")(catalogH.UnlinkAgentSkill))

		orgProtected.HandleFunc("GET /v1/skills",
			requirePerm("skills", "read")(catalogH.ListSkills))
		// Built-in skills: read-only and the same for every org, but gated on the
		// same permission so prompt content stays behind one door.
		orgProtected.HandleFunc("GET /v1/system-skills",
			requirePerm("skills", "read")(catalogH.ListSystemSkills))
		orgProtected.HandleFunc("POST /v1/skills",
			requirePerm("skills", "create")(catalogH.CreateSkill))
		orgProtected.HandleFunc("GET /v1/skills/{skillId}",
			requirePerm("skills", "read")(catalogH.GetSkill))
		orgProtected.HandleFunc("PATCH /v1/skills/{skillId}",
			requirePerm("skills", "update")(catalogH.UpdateSkill))
		orgProtected.HandleFunc("DELETE /v1/skills/{skillId}",
			requirePerm("skills", "delete")(catalogH.DeleteSkill))

		orgProtected.HandleFunc("GET /v1/directives",
			requirePerm("directives", "read")(catalogH.ListDirectives))
		orgProtected.HandleFunc("POST /v1/directives",
			requirePerm("directives", "create")(catalogH.CreateDirective))
		orgProtected.HandleFunc("GET /v1/directives/{directiveId}",
			requirePerm("directives", "read")(catalogH.GetDirective))
		orgProtected.HandleFunc("PATCH /v1/directives/{directiveId}",
			requirePerm("directives", "update")(catalogH.UpdateDirective))
		orgProtected.HandleFunc("DELETE /v1/directives/{directiveId}",
			requirePerm("directives", "delete")(catalogH.DeleteDirective))
	}

	// Project runtime configuration: per-repository variables.
	if projectRuntimeH != nil {
		orgProtected.HandleFunc("GET /v1/projects/{projectId}/repositories/{repositoryId}/variables",
			requirePrjPerm("project", "read")(projectRuntimeH.ListVariables))
		orgProtected.HandleFunc("PUT /v1/projects/{projectId}/repositories/{repositoryId}/variables/{name}",
			requirePrjPerm("project", "update")(projectRuntimeH.UpsertVariable))
		orgProtected.HandleFunc("DELETE /v1/projects/{projectId}/repositories/{repositoryId}/variables/{name}",
			requirePrjPerm("project", "update")(projectRuntimeH.DeleteVariable))
		orgProtected.HandleFunc("GET /v1/projects/{projectId}/declared_requirements",
			requirePrjPerm("project", "read")(projectRuntimeH.DeclaredRequirements))

		// MCP servers: organization-scoped catalog exposed to agent loops
		// and the assistant chat. Write grants the agent external
		// capabilities → dedicated org mcp_server permission (admin-only
		// write; read for all roles). Project links are project-scoped.
		orgProtected.HandleFunc("GET /v1/mcp-servers",
			requirePerm("mcp_server", "read")(projectRuntimeH.ListMcpServers))
		orgProtected.HandleFunc("PUT /v1/mcp-servers/{name}",
			requirePerm("mcp_server", "write")(projectRuntimeH.UpsertMcpServer))
		orgProtected.HandleFunc("DELETE /v1/mcp-servers/{name}",
			requirePerm("mcp_server", "write")(projectRuntimeH.DeleteMcpServer))
		orgProtected.HandleFunc("POST /v1/mcp-servers/{name}/inspect",
			requirePerm("mcp_server", "write")(projectRuntimeH.InspectMcpServer))
		orgProtected.HandleFunc("PUT /v1/projects/{projectId}/mcp-servers/{name}/link",
			requirePrjPerm("mcp_server", "write")(projectRuntimeH.LinkMcpServer))
		orgProtected.HandleFunc("DELETE /v1/projects/{projectId}/mcp-servers/{name}/link",
			requirePrjPerm("mcp_server", "write")(projectRuntimeH.UnlinkMcpServer))
		if projectRuntimeH.McpOAuthEnabled() {
			orgProtected.HandleFunc("POST /v1/mcp-servers/{name}/oauth/start",
				requirePerm("mcp_server", "write")(projectRuntimeH.StartMcpOAuth))
			orgProtected.HandleFunc("POST /v1/mcp-servers/{name}/oauth/complete",
				requirePerm("mcp_server", "write")(projectRuntimeH.CompleteMcpOAuth))
		}
	}

	// Action runs + bindings (Automations)
	orgProtected.HandleFunc("GET /v1/projects/{projectId}/action-runs",
		requirePrjPerm("project", "read")(ticketsH.ListActionRuns))
	orgProtected.HandleFunc("GET /v1/projects/{projectId}/action-bindings",
		requirePrjPerm("project", "read")(ticketsH.ListActionBindings))
	orgProtected.HandleFunc("PUT /v1/projects/{projectId}/action-bindings/{actionKind}",
		requirePrjPerm("project", "update")(ticketsH.UpsertActionBinding))

	// Ticket trackers
	orgProtected.HandleFunc("GET /v1/projects/{projectId}/ticket-trackers",
		requirePrjPerm("tickets", "read")(ticketsH.ListTrackers))
	orgProtected.HandleFunc("GET /v1/ticket-trackers/{ticketTrackerId}", ticketsH.GetTracker)
	orgProtected.HandleFunc("DELETE /v1/ticket-trackers/{ticketTrackerId}", ticketsH.DeleteTracker)

	// Board (cross-project aggregate; per-project read access enforced in the use case)
	orgProtected.HandleFunc("GET /v1/board", ticketsH.GetBoard)

	// Tickets (scoped under tracker)
	orgProtected.HandleFunc("POST /v1/ticket-trackers/{ticketTrackerId}/tickets", ticketsH.CreateTicket)
	orgProtected.HandleFunc("GET /v1/ticket-trackers/{ticketTrackerId}/tickets", ticketsH.ListTickets)

	// Tickets (flat)
	orgProtected.HandleFunc("GET /v1/tickets/{ticketId}", ticketsH.GetTicket)
	orgProtected.HandleFunc("PATCH /v1/tickets/{ticketId}", ticketsH.UpdateTicket)
	orgProtected.HandleFunc("DELETE /v1/tickets/{ticketId}", ticketsH.DeleteTicket)
	orgProtected.HandleFunc("POST /v1/tickets/{ticketId}/transition", ticketsH.TransitionTicket)
	orgProtected.HandleFunc("POST /v1/tickets/{ticketId}/publish", ticketsH.PublishTicket)
	orgProtected.HandleFunc("POST /v1/tickets/{ticketId}/git-sync", ticketsH.EnqueueGitSync)
	orgProtected.HandleFunc("GET /v1/tickets/{ticketId}/branch-status", ticketsH.GetBranchStatus)

	// Members (people assignees)
	orgProtected.HandleFunc("POST /v1/tickets/{ticketId}/members", ticketsH.AssignMember)
	orgProtected.HandleFunc("GET /v1/tickets/{ticketId}/members", ticketsH.ListMembers)
	orgProtected.HandleFunc("DELETE /v1/tickets/{ticketId}/members/{accountId}", ticketsH.UnassignMember)

	// Labels
	orgProtected.HandleFunc("POST /v1/tickets/{ticketId}/labels", ticketsH.AddLabel)
	orgProtected.HandleFunc("GET /v1/tickets/{ticketId}/labels", ticketsH.ListLabels)
	orgProtected.HandleFunc("DELETE /v1/tickets/{ticketId}/labels", ticketsH.RemoveLabel)

	// Relations
	orgProtected.HandleFunc("POST /v1/tickets/{ticketId}/relations", ticketsH.AddRelation)
	orgProtected.HandleFunc("GET /v1/tickets/{ticketId}/relations", ticketsH.ListRelations)
	orgProtected.HandleFunc("DELETE /v1/tickets/{ticketId}/relations/{relationId}", ticketsH.RemoveRelation)

	// Threads
	orgProtected.HandleFunc("POST /v1/tickets/{ticketId}/threads", ticketsH.CreateThread)
	orgProtected.HandleFunc("GET /v1/tickets/{ticketId}/threads", ticketsH.ListThreads)
	orgProtected.HandleFunc("PATCH /v1/threads/{threadId}", ticketsH.UpdateThread)
	orgProtected.HandleFunc("DELETE /v1/threads/{threadId}", ticketsH.DeleteThread)

	// Comment pins (element-anchored preview comments)
	orgProtected.HandleFunc("POST /v1/tickets/{ticketId}/comment-pins", ticketsH.CreateCommentPin)
	orgProtected.HandleFunc("GET /v1/tickets/{ticketId}/comment-pins", ticketsH.ListCommentPins)
	orgProtected.HandleFunc("PATCH /v1/comment-pins/{pinId}", ticketsH.UpdateCommentPin)
	orgProtected.HandleFunc("DELETE /v1/comment-pins/{pinId}", ticketsH.DeleteCommentPin)
	orgProtected.HandleFunc("POST /v1/comment-pins/{pinId}/messages", ticketsH.CreateCommentPinMessage)

	// Events (append-only activity log)
	orgProtected.HandleFunc("GET /v1/tickets/{ticketId}/events", ticketsH.ListEvents)

	orgProtected.HandleFunc("GET /v1/tickets/{ticketId}/variable-overlays", ticketsH.ListVariableOverlays)
	orgProtected.HandleFunc("PUT /v1/tickets/{ticketId}/variable-overlays/{repositoryId}/{name}", ticketsH.UpsertVariableOverlay)
	orgProtected.HandleFunc("DELETE /v1/tickets/{ticketId}/variable-overlays/{repositoryId}/{name}", ticketsH.DeleteVariableOverlay)
	orgProtected.HandleFunc("PATCH /v1/tickets/{ticketId}/runtime-vars", ticketsH.PatchRuntimeVars)

	if environmentsH != nil {
		orgProtected.HandleFunc("POST /v1/environments", environmentsH.CreateEnvironment)
		orgProtected.HandleFunc("GET /v1/environments", environmentsH.ListEnvironments)
		orgProtected.HandleFunc("GET /v1/environments/{environmentId}", environmentsH.GetEnvironment)
		orgProtected.HandleFunc("POST /v1/environments/{environmentId}/reboot", environmentsH.RebootEnvironment)
		orgProtected.HandleFunc("DELETE /v1/environments/{environmentId}", environmentsH.DestroyEnvironment)
		orgProtected.HandleFunc("POST /v1/environments/{environmentId}/terminal-tickets", environmentsH.IssueTerminalTicket)
	}

	if orgStorageH != nil {
		orgProtected.HandleFunc("POST /v1/threads/{threadId}/attachments", ticketsH.UploadAttachment)
	}

	// Messages
	orgProtected.HandleFunc("POST /v1/threads/{threadId}/messages", ticketsH.CreateMessage)
	orgProtected.HandleFunc("GET /v1/threads/{threadId}/messages", ticketsH.ListMessages)

	// Agentic chat: posting a mention starts an agent turn (async).
	if agenticH != nil {
		orgProtected.HandleFunc("POST /v1/threads/{threadId}/agentic",
			requirePerm("agentic", "use")(agenticH.Send))
		orgProtected.HandleFunc("POST /v1/threads/{threadId}/agentic/answer",
			requirePerm("agentic", "use")(agenticH.Answer))
	}

	if chatH != nil {
		// Assistant threads (type=ASSISTANT, no ticket) — specialized surface.
		registerAssistantThreadRoutes := func(prefix string) {
			orgProtected.HandleFunc("POST "+prefix,
				requirePerm("chat", "use")(chatH.CreateConversation))
			orgProtected.HandleFunc("GET "+prefix,
				requirePerm("chat", "use")(chatH.ListConversations))
			orgProtected.HandleFunc("GET "+prefix+"/{id}",
				requirePerm("chat", "use")(chatH.GetConversation))
			orgProtected.HandleFunc("PATCH "+prefix+"/{id}",
				requirePerm("chat", "use")(chatH.UpdateConversation))
			orgProtected.HandleFunc("DELETE "+prefix+"/{id}",
				requirePerm("chat", "use")(chatH.ArchiveConversation))
			orgProtected.HandleFunc("GET "+prefix+"/{id}/messages",
				requirePerm("chat", "use")(chatH.ListMessages))
			orgProtected.HandleFunc("GET "+prefix+"/{id}/messages/{mid}",
				requirePerm("chat", "use")(chatH.GetMessage))
			orgProtected.HandleFunc("POST "+prefix+"/{id}/messages",
				requirePerm("chat", "use")(chatH.SendMessage))
		}
		registerAssistantThreadRoutes("/v1/assistant/threads")
		// Legacy aliases — same handlers; prefer /v1/assistant/threads.
		registerAssistantThreadRoutes("/v1/chat/conversations")
	}

	if sessionsH != nil {
		orgProtected.HandleFunc("POST /v1/projects/{projectId}/sessions",
			requirePrjPerm("session", "create")(sessionsH.CreateSession))
		orgProtected.HandleFunc("GET /v1/projects/{projectId}/sessions",
			requirePrjPerm("session", "use")(sessionsH.ListSessions))
		orgProtected.HandleFunc("GET /v1/sessions/{ticketId}",
			requirePerm("session", "use")(sessionsH.GetSession))
		orgProtected.HandleFunc("GET /v1/sessions/{ticketId}/messages",
			requirePerm("session", "use")(sessionsH.ListMessages))
		orgProtected.HandleFunc("POST /v1/sessions/{ticketId}/messages",
			requirePerm("session", "use")(sessionsH.SendMessage))
		orgProtected.HandleFunc("POST /v1/sessions/{ticketId}/inbound/pressure",
			requirePerm("session", "use")(sessionsH.PressureInbound))
		orgProtected.HandleFunc("GET /v1/sessions/{ticketId}/inbound",
			requirePerm("session", "use")(sessionsH.ListInbound))
		orgProtected.HandleFunc("PATCH /v1/sessions/{ticketId}/inbound/{inboundId}",
			requirePerm("session", "use")(sessionsH.UpdateInbound))
		orgProtected.HandleFunc("DELETE /v1/sessions/{ticketId}/inbound/{inboundId}",
			requirePerm("session", "use")(sessionsH.DeleteInbound))
		orgProtected.HandleFunc("POST /v1/sessions/{ticketId}/inbound",
			requirePerm("session", "use")(sessionsH.EnqueueInbound))
		orgProtected.HandleFunc("POST /v1/sessions/{ticketId}/interrupt",
			requirePerm("session", "use")(sessionsH.Interrupt))
		orgProtected.HandleFunc("POST /v1/sessions/{ticketId}/answer",
			requirePerm("session", "use")(sessionsH.AnswerAsk))
		orgProtected.HandleFunc("POST /v1/sessions/{ticketId}/transition",
			requirePerm("session", "use")(sessionsH.Transition))
	}

	// Organization memory: members read it, admins curate it. Approving a
	// proposal creates a directive, so it also needs directives:create.
	if memoryOrgH != nil {
		orgProtected.HandleFunc("GET /v1/memory/notes",
			requirePerm("memory", "read")(memoryOrgH.List))
		orgProtected.HandleFunc("PATCH /v1/memory/notes/{noteId}",
			requirePerm("memory", "write")(memoryOrgH.Patch))
		orgProtected.HandleFunc("POST /v1/memory/notes/{noteId}/archive",
			requirePerm("memory", "write")(memoryOrgH.Archive))
		orgProtected.HandleFunc("POST /v1/memory/notes/{noteId}/restore",
			requirePerm("memory", "write")(memoryOrgH.Restore))
		orgProtected.HandleFunc("DELETE /v1/memory/notes/{noteId}",
			requirePerm("memory", "write")(memoryOrgH.Delete))
		orgProtected.HandleFunc("POST /v1/memory/proposals/{noteId}/approve",
			requirePerm("memory", "write")(requirePerm("directives", "create")(memoryOrgH.Approve)))
		orgProtected.HandleFunc("POST /v1/memory/proposals/{noteId}/reject",
			requirePerm("memory", "write")(memoryOrgH.Reject))
	}

	protected.Handle("/v1/projects/", withOrg(orgProtected))
	protected.Handle("/v1/projects", withOrg(orgProtected))
	protected.Handle("/v1/organizations/", withOrg(orgProtected))
	protected.Handle("/v1/organizations", withOrg(orgProtected))
	protected.Handle("/v1/organization-settings", withOrg(orgProtected))
	if catalogH != nil || orgStorageH != nil {
		protected.Handle("/v1/agents/", withOrg(orgProtected))
		protected.Handle("/v1/agents", withOrg(orgProtected))
	}
	if catalogH != nil {
		protected.Handle("/v1/skills/", withOrg(orgProtected))
		protected.Handle("/v1/skills", withOrg(orgProtected))
		// Its own prefix: orgProtected only receives what is mounted here, so
		// registering the handler is not enough to make the path reachable.
		protected.Handle("/v1/system-skills", withOrg(orgProtected))
		protected.Handle("/v1/directives/", withOrg(orgProtected))
		protected.Handle("/v1/directives", withOrg(orgProtected))
	}
	protected.Handle("/v1/board", withOrg(orgProtected))
	protected.Handle("/v1/ticket-trackers/", withOrg(orgProtected))
	protected.Handle("/v1/tickets/", withOrg(orgProtected))
	if projectRuntimeH != nil {
		protected.Handle("/v1/mcp-servers/", withOrg(orgProtected))
		protected.Handle("/v1/mcp-servers", withOrg(orgProtected))
	}
	if environmentsH != nil {
		protected.Handle("/v1/environments/", withOrg(orgProtected))
		protected.Handle("/v1/environments", withOrg(orgProtected))
	}
	protected.Handle("/v1/threads/", withOrg(orgProtected))
	if memoryOrgH != nil {
		protected.Handle("/v1/memory/", withOrg(orgProtected))
	}
	protected.Handle("/v1/comment-pins/", withOrg(orgProtected))
	if chatH != nil {
		protected.Handle("/v1/assistant/", withOrg(orgProtected))
		protected.Handle("/v1/assistant", withOrg(orgProtected))
		protected.Handle("/v1/chat/", withOrg(orgProtected))
		protected.Handle("/v1/chat", withOrg(orgProtected))
	}
	if sessionsH != nil {
		protected.Handle("/v1/sessions/", withOrg(orgProtected))
		protected.Handle("/v1/sessions", withOrg(orgProtected))
	}
	// Org-scoped integration routes. The auth-only install/oauth callback
	// routes above use more specific method+path patterns, which Go 1.22's
	// ServeMux precedes over this prefix handler — that keeps the install
	// flow from being gated by X-Organization-Id.
	if integrationsH != nil && integrationsH.UserOAuthEnabled() {
		protected.Handle("/v1/integrations/github/user/", withOrg(orgProtected))
		protected.Handle("POST /v1/integrations/github/oauth/start", withOrg(orgProtected))
	}
	// Org-scoped Slack routes. The public oauth callback and the auth-only
	// oauth complete use more specific patterns and are not routed here.
	if integrationsH != nil && integrationsH.SlackEnabled() {
		protected.Handle("POST /v1/integrations/slack/oauth/start", withOrg(orgProtected))
		protected.Handle("GET /v1/integrations/slack/status", withOrg(orgProtected))
		protected.Handle("DELETE /v1/integrations/slack", withOrg(orgProtected))
	}
	if supabaseH != nil && supabaseH.Enabled() {
		protected.Handle("/v1/integrations/supabase/", withOrg(orgProtected))
	}
	if billingH != nil {
		protected.Handle("/v1/billing/", withOrg(orgProtected))
		protected.Handle("/v1/billing", withOrg(orgProtected))
	}
	// Routes registered on orgProtected are only reachable through a mount here.
	if llmCredentialsH != nil {
		protected.Handle("/v1/llm-credentials/", withOrg(orgProtected))
		protected.Handle("/v1/llm-credentials", withOrg(orgProtected))
	}
	if llmModelsH != nil {
		protected.Handle("/v1/llm-models", withOrg(orgProtected))
	}
	if llmSpendLimitsH != nil {
		protected.Handle("/v1/llm-spend-limits", withOrg(orgProtected))
	}

	// Template routes sit under /v1/templates/ — authMw already wraps them
	// in the protected mux above.

	mux.Handle("/v1/", middleware.Recovery()(authMw(protected)))
}

func handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("meta") == "signature" {
		httputil.WriteJSON(w, http.StatusOK, map[string]any{
			"status":    "ok",
			"signature": buildmeta.MetaSignatureField(),
		})
		return
	}
	httputil.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// RegisterV2Routes mounts /v2: one thread resource for every thread type
// (CONTRACT.md §13.2). It sits behind the same auth, scope and organization
// middleware as the org-scoped /v1 routes; each handler then applies the
// read permissions of the old route for the thread's type. A nil handler
// leaves /v2 unmounted.
func RegisterV2Routes(mux *http.ServeMux, container *di.Container, orgs output.OrganizationRepository, threadsH *ThreadsV2Handler, authMw func(http.Handler) http.Handler) {
	if threadsH == nil {
		return
	}
	v2 := http.NewServeMux()
	v2.HandleFunc("GET /v2/threads/{threadId}", threadsH.GetThread)
	v2.HandleFunc("GET /v2/threads/{threadId}/messages", threadsH.ListMessages)
	v2.HandleFunc("POST /v2/threads/{threadId}/messages", threadsH.SendMessage)
	v2.HandleFunc("POST /v2/threads/{threadId}/messages/{messageId}/answer", threadsH.Answer)
	v2.HandleFunc("POST /v2/threads/{threadId}/interrupt", threadsH.Interrupt)
	v2.HandleFunc("POST /v2/threads/{threadId}/rewind", threadsH.Rewind)
	v2.HandleFunc("POST /v2/threads/{threadId}/restore", threadsH.Restore)
	v2.HandleFunc("POST /v2/threads/{threadId}/fork-session", threadsH.ForkSession)
	v2.HandleFunc("GET /v2/threads/{threadId}/version-marks", threadsH.ListVersionMarks)
	v2.HandleFunc("PUT /v2/threads/{threadId}/version-marks/{turnId}", threadsH.SetVersionMark)
	scopeMw := middleware.Scope(container)
	orgMw := middleware.Organization(orgs)
	mux.Handle("/v2/", middleware.Recovery()(authMw(scopeMw(orgMw(v2)))))
}
