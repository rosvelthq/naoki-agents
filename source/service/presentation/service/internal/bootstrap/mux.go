package bootstrap

import (
	"context"
	"errors"
	"net/http"

	"naokiagents/service/adapters/httpapi/platform"
	"naokiagents/service/core/application/interfaces"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/infrastructure/di"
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
		// MCP OAuth routes are enabled only when a signing secret is set.
		if d.Config.MCP.Enabled && d.Config.MCP.OAuthStateSecret != "" {
			projectRuntimeHandler.WithMcpOAuth(d.Config.MCP.CallbackRedirectURL)
		}
	}
	ticketsHandler := platform.NewTicketsHandler()
	var environmentsHandler *platform.EnvironmentsHandler
	if d.Infra.Ecosystem != nil {
		environmentsHandler = platform.NewEnvironmentsHandler(
			d.Config.Application.EnvironmentDomain,
			d.Config.Application.BaseURL,
			d.Infra.AuthProvider,
			d.App.Container(),
			d.Infra.EnvironmentRoutingReader,
			d.Infra.Ecosystem,
			d.Infra.Logger,
			d.Config.Secrets.EnvironmentSessionSecret,
		)
	}

	orgsHandler := platform.NewOrganizationsHandler(
		uc.CreateOrganization, d.Repos.Organization,
	).WithRuntimeSettings(uc.GetRuntimeSettings, uc.UpdateRuntimeSettings)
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
	var supabaseIntegrationsHandler *platform.SupabaseIntegrationsHandler
	if uc.StartSupabaseOAuth != nil && uc.CompleteSupabaseOAuth != nil {
		supabaseIntegrationsHandler = platform.NewSupabaseIntegrationsHandler(platform.SupabaseIntegrationsDeps{
			Start: uc.StartSupabaseOAuth, Complete: uc.CompleteSupabaseOAuth,
			ListConnections: uc.ListSupabaseConnections, Disconnect: uc.DisconnectSupabase,
			Discover: uc.DiscoverSupabaseProjects, Link: uc.LinkSupabaseProject,
			ListLinks: uc.ListProjectIntegrations, References: uc.ListIntegrationReferences,
			Rename: uc.RenameIntegrationResource, Unlink: uc.UnlinkSupabaseProject, CallbackRedirectURL: d.Config.SupabaseIntegrations.CallbackRedirectURL,
		})
	}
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
	// Slack also lives on the integrations handler. Create a bare handler when
	// only Slack is configured (no GitHub install); GitHub routes stay gated
	// behind InstallEnabled/UserOAuthEnabled.
	if uc.StartSlackOAuth != nil && uc.CompleteSlackOAuth != nil {
		if integrationsHandler == nil {
			integrationsHandler = platform.NewIntegrationsHandler(nil, nil, "")
		}
		integrationsHandler.WithSlack(platform.NewSlackDeps(
			uc.StartSlackOAuth, uc.CompleteSlackOAuth,
			uc.SlackStatus, uc.SlackDisconnect,
			d.Config.Slack.CallbackRedirectURL,
		))
	}

	var repositoriesHandler *platform.RepositoriesHandler
	if d.Repos.Template != nil && d.Infra.VCSRegistry != nil {
		repositoriesHandler = platform.NewRepositoriesHandler(d.Repos.Template, true)
	}

	var chatHandler *platform.ChatHandler
	if d.Config.Chat.Enabled {
		chatHandler = platform.NewChatHandler()
	}
	var sessionsHandler *platform.SessionsHandler
	if d.Config.Sessions.Enabled {
		sessionsHandler = platform.NewSessionsHandler()
	}
	var agenticHandler *platform.AgenticHandler
	if d.Config.Agentic.Enabled {
		agenticHandler = platform.NewAgenticHandler()
	}

	// Memory: the services are singletons of the app container; without them
	// the routes are simply not registered.
	var memoryProfileHandler *platform.MemoryProfileHandler
	var memoryOrgHandler *platform.MemoryOrgHandler
	if d.App != nil {
		if users, ok := memoryService[interfaces.UserMemoryService](d); ok {
			memoryProfileHandler = platform.NewMemoryProfileHandler(users)
		}
		if orgs, ok := memoryService[interfaces.OrgMemoryService](d); ok {
			memoryOrgHandler = platform.NewMemoryOrgHandler(orgs)
		}
	}

	// /v2 threads read straight from the conversations service.
	var threadsV2Handler *platform.ThreadsV2Handler
	if d.Infra.Conversations != nil {
		threadsV2Handler = platform.NewThreadsV2Handler(d.Infra.Conversations, d.Repos.Account, d.Infra.Logger)
	}

	// Storage handlers are wired only when image storage is enabled.
	var avatarsHandler *platform.AvatarsHandler
	if uc.SetAvatar != nil {
		avatarsHandler = platform.NewAvatarsHandler(uc.SetAvatar, uc.GetAvatar, uc.RemoveAvatar)
	}
	var orgStorageHandler *platform.OrgStorageHandler
	if d.Services.ObjectStorage != nil {
		orgStorageHandler = platform.NewOrgStorageHandler()
	}

	var billingHandler *platform.BillingHandler
	if d.Config.Billing.Enabled {
		billingHandler = platform.NewBillingHandler(uc.ListBillingPlans, uc.CheckoutWebhook, uc.SubscriptionWebhook, d.Config.Billing.StripeWebhookSecret)
	}
	llmCredentialsHandler := platform.NewLLMCredentialsHandler(
		uc.CreateLLMCredential, uc.ListLLMCredentials, uc.DeleteLLMCredential, uc.VerifyLLMCredential,
	)
	llmModelsHandler := platform.NewLLMModelsHandler(uc.ListLLMModels, uc.UpdateLLMModels, uc.ResetLLMModels)
	llmSpendLimitsHandler := platform.NewLLMSpendLimitsHandler(uc.GetLLMSpendLimits, uc.UpdateLLMSpendLimits)
	var internalHandler *platform.InternalOperationsHandler
	if d.Services.AppvarsReload != nil && d.Infra.LLMRegistry != nil {
		internalHandler = platform.NewInternalOperationsHandler(
			platform.InternalReloadFunc(func(ctx context.Context) error {
				if err := d.Services.AppvarsReload.Reload(ctx); err != nil {
					return err
				}
				d.Infra.LLMRegistry.ReloadFromEnv()
				return nil
			}),
			d.Config.Appvars.ReloadSecret,
		)
		if d.Infra.MemoryPromotion != nil {
			internalHandler.WithProposals(d.Infra.MemoryPromotion)
		}
	}

	platform.RegisterRoutes(mux, d.App.Container(), d.Repos.Organization, backlogHandler, authHandler, platform.AuthRoutes{
		SignupEnabled:        d.Config.Auth.SignupEnabled,
		PasswordLoginEnabled: d.Config.Auth.PasswordLoginEnabled,
	}, projectsHandler, projectRuntimeHandler, ticketsHandler, environmentsHandler, webhooksHandler, integrationsHandler, supabaseIntegrationsHandler, repositoriesHandler, orgsHandler, prjMembersHandler, rolesHandler, catalogHandler, chatHandler, sessionsHandler, agenticHandler, avatarsHandler, orgStorageHandler, billingHandler, authMw, requirePerm, requirePrjPerm, internalHandler, memoryProfileHandler, memoryOrgHandler, llmCredentialsHandler, llmModelsHandler, llmSpendLimitsHandler)
	platform.RegisterV2Routes(mux, d.App.Container(), d.Repos.Organization, threadsV2Handler, authMw)
}

// memoryService resolves an optional memory singleton. Not registered means
// memory is off; any other failure is a broken graph and is logged.
func memoryService[T any](d *dependencies.Dependencies) (T, bool) {
	svc, err := di.Get[T](d.App.Container())
	if err != nil {
		if !errors.Is(err, di.ErrNotRegistered) && d.Infra.Logger != nil {
			d.Infra.Logger.Log(domainlog.NewError("memory: service unavailable, routes not registered",
				domainlog.Field("error", err.Error())))
		}
		return svc, false
	}
	return svc, true
}
