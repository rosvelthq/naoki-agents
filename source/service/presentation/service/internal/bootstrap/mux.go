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
	projectsHandler := platform.NewProjectsHandler()
	catalogHandler := platform.NewCatalogHandler()
	var projectRuntimeHandler *platform.ProjectRuntimeHandler
	if d.App != nil {
		projectRuntimeHandler = platform.NewProjectRuntimeHandler()
	}
	ticketsHandler := platform.NewTicketsHandler()

	orgsHandler := platform.NewOrganizationsHandler(
		uc.CreateOrganization, d.Repos.Organization,
	)
	prjMembersHandler := platform.NewProjectMembersHandler()
	rolesHandler := platform.NewRolesHandler(uc.ListOrgRoles, uc.ListProjectRoles)
	requirePerm, requirePrjPerm := platform.PermissionMiddleware()

	authMw := platform.AuthMiddleware(d.Infra.AuthProvider)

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
				d.Infra.VCSOAuthRedirectURL,
			))
		}
	}

	var repositoriesHandler *platform.RepositoriesHandler
	if d.Repos.Template != nil && d.Infra.VCSRegistry != nil {
		repositoriesHandler = platform.NewRepositoriesHandler(d.Repos.Template, true)
	}

	var chatHandler *platform.ChatHandler
	if d.Config.Chat.Enabled {
		chatHandler = platform.NewChatHandler()
	}

	var imagesHandler *platform.ImagesHandler
	if d.App != nil && d.Infra.BlobStore != nil {
		imagesHandler = platform.NewImagesHandler()
	}

	platform.RegisterRoutes(mux, d.App.Container(), d.Repos.Organization, backlogHandler, authHandler, projectsHandler, projectRuntimeHandler, ticketsHandler, webhooksHandler, integrationsHandler, repositoriesHandler, orgsHandler, prjMembersHandler, rolesHandler, catalogHandler, chatHandler, imagesHandler, authMw, requirePerm, requirePrjPerm)
}
