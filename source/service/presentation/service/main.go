package main

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"naokiagents/service/adapters/httpapi/platform"
	resolveforrepo "naokiagents/service/core/application/services/workspace"
	"naokiagents/service/core/application/workers"
	"naokiagents/service/presentation/service/internal/bootstrap"
)

func main() {
	cfg := bootstrap.LoadConfig()

	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()

	deps, err := bootstrap.Bootstrap(cfg)
	if err != nil {
		log.Fatalf("bootstrap: %v", err)
	}
	if resolveforrepo.DevSkipRepoBlob != "" {
		log.Printf("naoki: DevSkipRepoBlob=%q (resolve GitHub blob skipped for this build)", resolveforrepo.DevSkipRepoBlob)
	}

	if deps.GitHubPushInbox != nil {
		go func() {
			workers.StartPushWorker(workerCtx, deps.ContainerRuntime, deps.GitHubPushInbox)
		}()
	}
	if deps.WorkerPool != nil {
		go deps.WorkerPool.Run(workerCtx)
	}
	if deps.Reaper != nil {
		go deps.Reaper.Run(workerCtx)
	}
	mux := http.NewServeMux()

	authHandler := platform.NewAuthHandler(deps.AuthProvider, deps.Organizations, deps.Register, deps.Login, deps.ListMyOrganizations, deps.SendOTP, deps.VerifyOTP)
	projectsHandler := platform.NewProjectsHandler(
		deps.CreateProject, deps.ListProjects, deps.GetProject, deps.DeleteProject,
		deps.AddDirectives, deps.ListDirectives, deps.RemoveDirective,
	)
	var projectRuntimeHandler *platform.ProjectRuntimeHandler
	if deps.ListSecrets != nil {
		projectRuntimeHandler = platform.NewProjectRuntimeHandler(
			deps.ListEnvs, deps.UpsertEnv, deps.DeleteEnv,
			deps.ListSecrets, deps.UpsertSecret, deps.DeleteSecret,
			deps.DeclaredRequirements,
		)
	}
	ticketsHandler := platform.NewTicketsHandler(
		deps.ListTrackers, deps.GetTracker, deps.DeleteTracker,
		deps.CreateTicket, deps.GetTicket, deps.ListTickets, deps.UpdateTicket, deps.DeleteTicket, deps.TransitionTicket,
		deps.AddLabel, deps.RemoveLabel, deps.ListLabels,
		deps.AddRelation, deps.RemoveRelation, deps.ListRelations,
		deps.CreateThread, deps.ListThreads,
		deps.CreateMessage, deps.ListMessages,
		deps.PermissionEnforcer, deps.TicketTrackerRepo, deps.TicketRepo,
	)
	
	orgsHandler := platform.NewOrganizationsHandler(
		deps.CreateOrganization, deps.GetOrganization, deps.UpdateOrganization, deps.DeleteOrganization,
		deps.ListOrgMembers, deps.InviteOrgMember, deps.AcceptInvite, deps.UpdateOrgMember, deps.RemoveOrgMember,
	)
	prjMembersHandler := platform.NewProjectMembersHandler(
		deps.ListProjectMembers, deps.AddProjectMember, deps.UpdateProjectMember, deps.RemoveProjectMember,
	)
	rolesHandler := platform.NewRolesHandler(deps.ListOrgRoles, deps.ListPrjRoles)
	requirePerm, requirePrjPerm := platform.PermissionMiddleware(deps.PermissionEnforcer)

	authMw := platform.AuthMiddleware(deps.AuthProvider)
	orgMw := platform.OrganizationMiddleware(deps.Organizations)

	var webhooksHandler *platform.WebhooksHandler
	if deps.GitHubWebhookSecret != "" {
		webhooksHandler = platform.NewWebhooksHandler(
			deps.GitHubWebhookSecret,
			deps.InstallationEvent,
			deps.PullRequestEvent,
			deps.PullRequestReviewEvent,
			deps.PullRequestReviewCommentEvent,
			deps.IssueCommentEvent,
			deps.PushEvent,
		)
	}

	var integrationsHandler *platform.IntegrationsHandler
	if deps.StartGitHubInstall != nil && deps.CompleteGitHubInstall != nil {
		integrationsHandler = platform.NewIntegrationsHandler(
			deps.StartGitHubInstall, deps.CompleteGitHubInstall,
			deps.GitHubInstallSuccessRedirectURL,
		)
		if deps.StartGitHubUserOAuth != nil && deps.CompleteGitHubUserOAuth != nil {
			integrationsHandler.WithUserOAuth(platform.NewUserOAuthDeps(
				deps.StartGitHubUserOAuth, deps.CompleteGitHubUserOAuth,
				deps.ListUserInstallations, deps.ListInstallationRepositories,
				deps.LinkRepository, deps.ListRepositoryLinks,
				deps.GitHubOAuthRedirectURL,
			))
		}
	}

	var jobsHandler *platform.JobsHandler
	if deps.ListJobsByTicket != nil {
		jobsHandler = platform.NewJobsHandler(deps.ListJobsByTicket)
	}

	var repositoriesHandler *platform.RepositoriesHandler
	if deps.Templates != nil {
		repositoriesHandler = platform.NewRepositoriesHandler(
			deps.InitializeRepository,
			deps.Templates,
		)
	}

	platform.RegisterRoutes(mux, authHandler, projectsHandler, projectRuntimeHandler, ticketsHandler, webhooksHandler, integrationsHandler, jobsHandler, orgsHandler, prjMembersHandler, rolesHandler, repositoriesHandler, authMw, orgMw, requirePerm, requirePrjPerm)

	serverCfg := platform.ServerConfig{
		Addr:         cfg.Addr,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
	}
	srv := platform.NewServer(serverCfg, mux)

	go func() {
		fmt.Printf("Service API listening on %s\n", serverCfg.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	fmt.Println("Shutting down server...")
	workerCancel()

	shCtx, shCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shCancel()
	if err := srv.Shutdown(shCtx); err != nil {
		log.Fatalf("shutdown: %v", err)
	}
	if err := deps.Close(); err != nil {
		log.Printf("dependencies close: %v", err)
	}
	fmt.Println("Server stopped")
}
