//go:build integration

package integration

import (
	"fmt"
	"net/http"
	"sync"
	"testing"

	"naokiagents/service/adapters/httpapi/platform"
	"naokiagents/service/presentation/service/internal/bootstrap"
)

var (
	deps     *bootstrap.Dependencies
	depsErr  error
	depsOnce sync.Once
)

// Dependencies returns the shared bootstrapped app (one per test process).
func Dependencies(t *testing.T) *bootstrap.Dependencies {
	t.Helper()
	depsOnce.Do(func() {
		cfg := bootstrap.LoadConfig()
		if cfg.PublishableKey == "" {
			depsErr = fmt.Errorf("SUPABASE_PUBLISHABLE_KEY is required for integration tests")
			return
		}
		deps, depsErr = bootstrap.Bootstrap(cfg)
	})
	if depsErr != nil {
		t.Fatalf("bootstrap: %v", depsErr)
	}
	return deps
}

// Mux builds the same HTTP mux as production (platform.RegisterRoutes).
func Mux(t *testing.T) http.Handler {
	t.Helper()
	d := Dependencies(t)
	mux := http.NewServeMux()

	authHandler := platform.NewAuthHandler(d.AuthProvider, d.Organizations, d.Register, d.Login, d.ListMyOrganizations, d.SendOTP, d.VerifyOTP)
	projectsHandler := platform.NewProjectsHandler(
		d.CreateProject, d.ListProjects, d.GetProject, d.DeleteProject,
		d.AddDirectives, d.ListDirectives, d.RemoveDirective,
	)
	ticketsHandler := platform.NewTicketsHandler(
		d.ListTrackers, d.GetTracker, d.DeleteTracker,
		d.CreateTicket, d.GetTicket, d.ListTickets, d.UpdateTicket, d.DeleteTicket, d.TransitionTicket,
		d.AddLabel, d.RemoveLabel, d.ListLabels,
		d.AddRelation, d.RemoveRelation, d.ListRelations,
		d.CreateThread, d.ListThreads,
		d.CreateMessage, d.ListMessages,
		d.PermissionEnforcer, d.TicketTrackerRepo, d.TicketRepo,
	)
	
	orgsHandler := platform.NewOrganizationsHandler(
		d.CreateOrganization, d.GetOrganization, d.UpdateOrganization, d.DeleteOrganization,
		d.ListOrgMembers, d.InviteOrgMember, d.AcceptInvite, d.UpdateOrgMember, d.RemoveOrgMember,
	)
	prjMembersHandler := platform.NewProjectMembersHandler(
		d.ListProjectMembers, d.AddProjectMember, d.UpdateProjectMember, d.RemoveProjectMember,
	)
	rolesHandler := platform.NewRolesHandler(d.ListOrgRoles, d.ListPrjRoles)
	requirePerm, requirePrjPerm := platform.PermissionMiddleware(d.PermissionEnforcer)

	authMw := platform.AuthMiddleware(d.AuthProvider)
	orgMw := platform.OrganizationMiddleware(d.Organizations)

	var webhooksHandler *platform.WebhooksHandler
	if d.GitHubWebhookSecret != "" {
		webhooksHandler = platform.NewWebhooksHandler(
			d.GitHubWebhookSecret,
			d.InstallationEvent,
			d.PullRequestEvent,
			d.PullRequestReviewEvent,
			d.PullRequestReviewCommentEvent,
			d.IssueCommentEvent,
			d.PushEvent,
		)
	}

	var integrationsHandler *platform.IntegrationsHandler
	if d.StartGitHubInstall != nil && d.CompleteGitHubInstall != nil {
		integrationsHandler = platform.NewIntegrationsHandler(
			d.StartGitHubInstall, d.CompleteGitHubInstall,
			d.GitHubInstallSuccessRedirectURL,
		)
	}

	var jobsHandler *platform.JobsHandler
	if d.ListJobsByTicket != nil {
		jobsHandler = platform.NewJobsHandler(d.ListJobsByTicket)
	}

	var repositoriesHandler *platform.RepositoriesHandler
	if d.Templates != nil {
		repositoriesHandler = platform.NewRepositoriesHandler(
			d.InitializeRepository,
			d.Templates,
		)
	}

	var projectRuntimeHandler *platform.ProjectRuntimeHandler
	if d.ListSecrets != nil {
		projectRuntimeHandler = platform.NewProjectRuntimeHandler(
			d.ListEnvs, d.UpsertEnv, d.DeleteEnv,
			d.ListSecrets, d.UpsertSecret, d.DeleteSecret,
			d.DeclaredRequirements,
		)
	}
	platform.RegisterRoutes(mux, authHandler, projectsHandler, projectRuntimeHandler, ticketsHandler, webhooksHandler, integrationsHandler, jobsHandler, orgsHandler, prjMembersHandler, rolesHandler, repositoriesHandler, authMw, orgMw, requirePerm, requirePrjPerm)
	return mux
}
