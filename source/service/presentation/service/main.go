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
	"naokiagents/service/presentation/service/internal/bootstrap"
)

func main() {
	cfg := bootstrap.LoadConfig()

	deps, err := bootstrap.Bootstrap(cfg)
	if err != nil {
		log.Fatalf("bootstrap: %v", err)
	}

	mux := http.NewServeMux()

	authHandler := platform.NewAuthHandler(deps.AuthProvider, deps.Register, deps.Login, deps.ListMyOrganizations)
	projectsHandler := platform.NewProjectsHandler(
		deps.CreateProject, deps.ListProjects, deps.GetProject, deps.DeleteProject,
		deps.AddRepos, deps.ListRepos, deps.RemoveRepos,
		deps.AddDirectives, deps.ListDirectives, deps.RemoveDirective,
	)
	ticketsHandler := platform.NewTicketsHandler(
		deps.ListTrackers, deps.GetTracker, deps.DeleteTracker,
		deps.CreateTicket, deps.GetTicket, deps.ListTickets, deps.UpdateTicket, deps.DeleteTicket, deps.TransitionTicket,
		deps.AddLabel, deps.RemoveLabel, deps.ListLabels,
		deps.AddRelation, deps.RemoveRelation, deps.ListRelations,
		deps.CreateThread, deps.ListThreads,
		deps.CreateMessage, deps.ListMessages,
	)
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
			))
		}
	}

	platform.RegisterRoutes(mux, authHandler, projectsHandler, ticketsHandler, webhooksHandler, integrationsHandler, authMw, orgMw)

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
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Fatalf("shutdown: %v", err)
	}
	fmt.Println("Server stopped")
}
