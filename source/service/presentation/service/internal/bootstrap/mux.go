package bootstrap

import (
	"net/http"

	"naokiagents/service/adapters/httpapi/platform"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
)

// ConfigureHTTPMux registers production routes on mux from a bootstrapped dependency graph.
func ConfigureHTTPMux(mux *http.ServeMux, d *dependencies.Dependencies) {
	uc := d.UseCases

	backlogHandler := platform.NewBacklogHandler(uc.GenerateBacklog)

	authHandler := platform.NewAuthHandler(
		d.Infra.AuthProvider,
		uc.Signup, uc.Signin, uc.ListMyOrganizations,
		uc.SendOTP, uc.VerifyOTP,
	)
	projectsHandler := platform.NewProjectsHandler(
		uc.CreateProject, uc.CreateProjectFromBacklog,
		uc.ListProjects, uc.GetProject, uc.UpdateProject, uc.DeleteProject,
		uc.ListActiveProjectJobs,
	)
	catalogHandler := platform.NewCatalogHandler(
		uc.ListAgents, uc.GetAgent, uc.CreateAgent, uc.UpdateAgent, uc.DeleteAgent,
		uc.LinkAgentSkill, uc.UnlinkAgentSkill,
		uc.ListSkills, uc.GetSkill, uc.CreateSkill, uc.UpdateSkill, uc.DeleteSkill,
		uc.ListOrgDirectives, uc.GetDirective, uc.CreateDirective, uc.UpdateDirective, uc.DeleteDirective,
	)
	var projectRuntimeHandler *platform.ProjectRuntimeHandler
	if uc.ListProjectSecrets != nil {
		projectRuntimeHandler = platform.NewProjectRuntimeHandler(
			uc.ListProjectEnvs, uc.UpsertProjectEnv, uc.DeleteProjectEnv,
			uc.ListProjectSecrets, uc.UpsertProjectSecret, uc.DeleteProjectSecret,
			d.Services.DeclaredRequirements,
		)
	}
	ticketsHandler := platform.NewTicketsHandler(
		uc.ListTicketTrackers, uc.GetTicketTracker, uc.DeleteTicketTracker,
		uc.CreateTicket, uc.GetTicket, uc.ListTickets, uc.UpdateTicket, uc.DeleteTicket, d.Services.TicketMove,
		uc.AddTicketLabel, uc.RemoveTicketLabel, uc.ListTicketLabels,
		uc.AddTicketRelation, uc.RemoveTicketRelation, uc.ListTicketRelations,
		uc.CreateTicketThread, uc.ListTicketThreads,
		uc.CreateTicketMessage, uc.ListTicketMessages, uc.ListTicketEvents,
		d.Infra.PermissionEnforcer, d.Repos.TicketTracker, d.Repos.Ticket,
	)

	orgsHandler := platform.NewOrganizationsHandler(
		uc.CreateOrganization, uc.GetOrganization, uc.UpdateOrganization, uc.DeleteOrganization,
		uc.ListOrgMembers, uc.ListOrgInvites, uc.InviteOrgMember, uc.PreviewOrgInvite, uc.CancelOrgInvite, uc.AcceptOrgInvite, uc.UpdateOrgMember, uc.RemoveOrgMember,
	)
	prjMembersHandler := platform.NewProjectMembersHandler(
		uc.ListProjectMembers, uc.AddProjectMember, uc.UpdateProjectMember, uc.RemoveProjectMember,
	)
	rolesHandler := platform.NewRolesHandler(uc.ListOrgRoles, uc.ListProjectRoles)
	requirePerm, requirePrjPerm := platform.PermissionMiddleware(d.Infra.PermissionEnforcer)

	authMw := platform.AuthMiddleware(d.Infra.AuthProvider)
	orgMw := platform.OrganizationMiddleware(d.Repos.Organization)

	var webhooksHandler *platform.WebhooksHandler
	if d.Infra.VCSWebhookSecret != "" {
		webhooksHandler = platform.NewWebhooksHandler(
			d.Infra.VCSWebhookSecret,
			uc.VCSInstallationWebhook,
			uc.VCSPullRequestWebhook,
			uc.VCSPullRequestReviewWebhook,
			uc.VCSPullRequestReviewCommentWebhook,
			uc.VCSPushWebhook,
		)
	}

	var integrationsHandler *platform.IntegrationsHandler
	if uc.StartVCSInstall != nil && uc.CompleteVCSInstall != nil {
		integrationsHandler = platform.NewIntegrationsHandler(
			uc.StartVCSInstall, uc.CompleteVCSInstall,
			d.Infra.VCSInstallSuccessRedirectURL,
		)
		if uc.StartVCSOAuth != nil && uc.CompleteVCSOAuth != nil {
			integrationsHandler.WithUserOAuth(platform.NewUserOAuthDeps(
				uc.StartVCSOAuth, uc.CompleteVCSOAuth,
				uc.ListVCSInstallations, uc.ListVCSInstallationRepos,
				uc.LinkVCSRepository, uc.UnlinkVCSRepository, uc.ListVCSRepositoryLinks,
				d.Infra.VCSOAuthRedirectURL,
			))
		}
	}

	var repositoriesHandler *platform.RepositoriesHandler
	if d.Repos.Template != nil {
		repositoriesHandler = platform.NewRepositoriesHandler(
			uc.InitializeVCSRepository,
			d.Repos.Template,
		)
	}

	var chatHandler *platform.ChatHandler
	if d.Config.Chat.Enabled {
		chatHandler = platform.NewChatHandler(
			uc.CreateChatConversation,
			uc.GetChatConversation,
			uc.ListChatConversations,
			uc.UpdateChatConversation,
			uc.ArchiveChatConversation,
			uc.ListChatMessages,
			uc.GetChatMessage,
			uc.SendChatMessage,
		)
	}

	platform.RegisterRoutes(mux, backlogHandler, authHandler, projectsHandler, projectRuntimeHandler, ticketsHandler, webhooksHandler, integrationsHandler, repositoriesHandler, orgsHandler, prjMembersHandler, rolesHandler, catalogHandler, chatHandler, authMw, orgMw, requirePerm, requirePrjPerm)
}
