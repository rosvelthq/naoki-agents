package assistantwrites

import (
	"context"

	ticketmove "naokiagents/service/core/application/services/ticketmove"
	createagent "naokiagents/service/core/application/usecases/organizations/resources/agents/create"
	deleteagent "naokiagents/service/core/application/usecases/organizations/resources/agents/delete"
	linkskill "naokiagents/service/core/application/usecases/organizations/resources/agents/linkskill"
	listagents "naokiagents/service/core/application/usecases/organizations/resources/agents/list"
	unlinkskill "naokiagents/service/core/application/usecases/organizations/resources/agents/unlinkskill"
	updateagent "naokiagents/service/core/application/usecases/organizations/resources/agents/update"
	createdirective "naokiagents/service/core/application/usecases/organizations/resources/directives/create"
	deletedirective "naokiagents/service/core/application/usecases/organizations/resources/directives/delete"
	listdirectives "naokiagents/service/core/application/usecases/organizations/resources/directives/list"
	updatedirective "naokiagents/service/core/application/usecases/organizations/resources/directives/update"
	createproject "naokiagents/service/core/application/usecases/projects/resources/projects/create"
	deleteproject "naokiagents/service/core/application/usecases/projects/resources/projects/delete"
	listprojects "naokiagents/service/core/application/usecases/projects/resources/projects/list"
	updateproject "naokiagents/service/core/application/usecases/projects/resources/projects/update"
	createticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/create"
	deleteticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/delete"
	updateticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/update"
	startoauth "naokiagents/service/core/application/usecases/vcs/capabilities/oauth/start"
	listinsts "naokiagents/service/core/application/usecases/vcs/resources/installations/list"
	createlink "naokiagents/service/core/application/usecases/vcs/resources/links/create"
	initializerepo "naokiagents/service/core/application/usecases/vcs/resources/repositories/initialize"
	listinstrepos "naokiagents/service/core/application/usecases/vcs/resources/repositories/listforinstallation"
	"naokiagents/service/core/ports/output"
)

// The following narrow interfaces decouple the write tools from the concrete
// use-case structs, keeping the package testable. Each mirrors the standard
// interfaces.UseCase[Command, Response] contract for one operation.

type (
	ticketCreator interface {
		Execute(ctx context.Context, cmd createticket.Command) (createticket.Response, error)
	}
	ticketUpdater interface {
		Execute(ctx context.Context, cmd updateticket.Command) (updateticket.Response, error)
	}
	ticketDeleter interface {
		Execute(ctx context.Context, cmd deleteticket.Command) (deleteticket.Response, error)
	}

	projectCreator interface {
		Execute(ctx context.Context, cmd createproject.Command) (createproject.Response, error)
	}
	projectUpdater interface {
		Execute(ctx context.Context, cmd updateproject.Command) (updateproject.Response, error)
	}
	projectDeleter interface {
		Execute(ctx context.Context, cmd deleteproject.Command) (deleteproject.Response, error)
	}
	projectLister interface {
		Execute(ctx context.Context, cmd listprojects.Command) (listprojects.Response, error)
	}

	repoInitializer interface {
		Execute(ctx context.Context, cmd initializerepo.Command) (initializerepo.Response, error)
	}

	// GitHub connection (user OAuth + repo linking). All optional: nil when
	// GitHub user OAuth is not configured on the deployment.
	githubOAuthStarter interface {
		Execute(ctx context.Context, cmd startoauth.Command) (startoauth.Response, error)
	}
	githubInstallationsLister interface {
		Execute(ctx context.Context, cmd listinsts.Command) (listinsts.Response, error)
	}
	githubReposLister interface {
		Execute(ctx context.Context, cmd listinstrepos.Command) (listinstrepos.Response, error)
	}
	githubRepoLinker interface {
		Execute(ctx context.Context, cmd createlink.Command) (createlink.Response, error)
	}

	agentCreator interface {
		Execute(ctx context.Context, cmd createagent.Command) (createagent.Response, error)
	}
	agentUpdater interface {
		Execute(ctx context.Context, cmd updateagent.Command) (updateagent.Response, error)
	}
	agentDeleter interface {
		Execute(ctx context.Context, cmd deleteagent.Command) (deleteagent.Response, error)
	}
	agentLister interface {
		Execute(ctx context.Context, cmd listagents.Command) (listagents.Response, error)
	}
	skillLinker interface {
		Execute(ctx context.Context, cmd linkskill.Command) (linkskill.Response, error)
	}
	skillUnlinker interface {
		Execute(ctx context.Context, cmd unlinkskill.Command) (unlinkskill.Response, error)
	}

	directiveCreator interface {
		Execute(ctx context.Context, cmd createdirective.Command) (createdirective.Response, error)
	}
	directiveUpdater interface {
		Execute(ctx context.Context, cmd updatedirective.Command) (updatedirective.Response, error)
	}
	directiveDeleter interface {
		Execute(ctx context.Context, cmd deletedirective.Command) (deletedirective.Response, error)
	}
	directiveLister interface {
		Execute(ctx context.Context, cmd listdirectives.Command) (listdirectives.Response, error)
	}
)

// Deps carries the use cases and repositories the write tools delegate to.
// Optional fields may be nil; the corresponding tool then reports that the
// capability is not configured rather than panicking.
type Deps struct {
	// Tickets
	CreateTicket ticketCreator
	UpdateTicket ticketUpdater
	DeleteTicket ticketDeleter
	TicketMove   ticketmove.TicketMoveService
	Trackers     output.TicketTrackerRepository

	// Projects
	CreateProject projectCreator
	UpdateProject projectUpdater
	DeleteProject projectDeleter
	ListProjects  projectLister

	// Templates
	Templates      output.TemplateRepository
	InitializeRepo repoInitializer // optional: nil when hosted VCS is not configured

	// GitHub connection (optional: all nil when user OAuth is unconfigured).
	// The tools degrade gracefully, reporting that the capability is not
	// configured rather than panicking, so the chat keeps working without VCS.
	StartGitHubOAuth        githubOAuthStarter
	ListGitHubInstallations githubInstallationsLister
	ListGitHubRepos         githubReposLister
	LinkGitHubRepo          githubRepoLinker

	// Agents
	CreateAgent agentCreator
	UpdateAgent agentUpdater
	DeleteAgent agentDeleter
	ListAgents  agentLister
	LinkSkill   skillLinker
	UnlinkSkill skillUnlinker

	// Directives
	CreateDirective directiveCreator
	UpdateDirective directiveUpdater
	DeleteDirective directiveDeleter
	ListDirectives  directiveLister

	Log output.Logger
}
