package composition

import (
	ghblobreader "naokiagents/service/adapters/naokifileblobreader/github"
	environmentrepo "naokiagents/service/adapters/repositories/environmentrepository/postgresql"
	bootenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/boot"
	createenvironment "naokiagents/service/core/application/usecases/orchestrator/resources/environments/create"
	destroyenvironment "naokiagents/service/core/application/usecases/orchestrator/resources/environments/destroy"
	getenvironment "naokiagents/service/core/application/usecases/orchestrator/resources/environments/get"
	listenvironments "naokiagents/service/core/application/usecases/orchestrator/resources/environments/list"
	rebootenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/reboot"
	"naokiagents/service/core/application/interfaces"
	environmentlifecycle "naokiagents/service/core/application/services/environments/environmentlifecycle"
	declaredreqs "naokiagents/service/core/application/services/projects"
	resolverepofile "naokiagents/service/core/application/services/workspace"
	wsshellsteps "naokiagents/service/core/application/services/workspace/shellsteps"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

func registerEnvironmentUseCases(c *di.Container, deps RegisterDeps, org func(*di.Scope) input.CurrentOrganization) {
	if deps.EnvironmentsProvider == nil {
		return
	}

	di.Register(c, di.Scoped, func(s *di.Scope) output.EnvironmentRepository {
		return environmentrepo.NewRepository(deps.PG, org(s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) interfaces.EnvironmentLifecycleService {
		return environmentlifecycle.NewService(
			di.Resolve[output.EnvironmentRepository](s),
			deps.EnvironmentsProvider,
			deps.JobDispatch,
			deps.Broadcast,
		)
	})
	if deps.VCSRegistry != nil {
		di.Register(c, di.Scoped, func(*di.Scope) interfaces.WorkspaceShellStepsService {
			return wsshellsteps.NewService()
		})
	}
	if deps.VCSRegistry != nil && !deps.JobsEnabled {
		blobReader := ghblobreader.NewReader(deps.VCSRegistry)
		di.Register(c, di.Scoped, func(*di.Scope) resolverepofile.Service {
			return resolverepofile.NewService(deps.Platform.VCSRepository, blobReader, deps.Platform.Naokifile)
		})
	}

	environmentCfg := createenvironment.Config{
		EnvironmentDomain: deps.EnvironmentDomain,
		PublicBaseURL:     deps.EnvironmentPublicBaseURL,
		TTL:               deps.EnvironmentTTL,
	}
	readCfg := getenvironment.Config{EnvironmentDomain: deps.EnvironmentDomain, PublicBaseURL: deps.EnvironmentPublicBaseURL}
	listCfg := listenvironments.Config{EnvironmentDomain: deps.EnvironmentDomain, PublicBaseURL: deps.EnvironmentPublicBaseURL}

	di.Register(c, di.Scoped, func(s *di.Scope) *createenvironment.UseCase {
		return createenvironment.NewUseCase(
			environmentCfg,
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.VCSRepositoryLinkRepository](s),
			deps.Platform.VCSInstallation,
			deps.VCSRegistry,
			deps.Platform.RepoImageBuild,
			di.Resolve[resolverepofile.Service](s),
			deps.Parser,
			di.Resolve[output.ProjectEnvRepository](s),
			di.Resolve[declaredreqs.Service](s),
			di.Resolve[interfaces.EnvironmentLifecycleService](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *bootenvironment.UseCase {
		return bootenvironment.NewUseCase(
			bootenvironment.Config{
				EnvironmentDomain: deps.EnvironmentDomain,
				PublicBaseURL:     deps.EnvironmentPublicBaseURL,
			},
			di.Resolve[output.EnvironmentRepository](s),
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.VCSRepositoryLinkRepository](s),
			deps.Platform.VCSInstallation,
			deps.VCSRegistry,
			deps.Platform.RepoImageBuild,
			di.Resolve[resolverepofile.Service](s),
			deps.Parser,
			di.Resolve[output.ProjectEnvRepository](s),
			di.Resolve[declaredreqs.Service](s),
			deps.EnvironmentsProvider,
			di.Resolve[interfaces.WorkspaceShellStepsService](s),
			deps.Broadcast,
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *getenvironment.UseCase {
		return getenvironment.NewUseCase(readCfg, di.Resolve[output.EnvironmentRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *listenvironments.UseCase {
		return listenvironments.NewUseCase(listCfg, di.Resolve[output.EnvironmentRepository](s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *destroyenvironment.UseCase {
		return destroyenvironment.NewUseCase(
			di.Resolve[interfaces.EnvironmentLifecycleService](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *rebootenvironment.UseCase {
		return rebootenvironment.NewUseCase(
			rebootenvironment.Config{
				EnvironmentDomain: deps.EnvironmentDomain,
				PublicBaseURL:     deps.EnvironmentPublicBaseURL,
				TTL:               deps.EnvironmentTTL,
			},
			di.Resolve[output.EnvironmentRepository](s),
			deps.EnvironmentsProvider,
			di.Resolve[interfaces.EnvironmentLifecycleService](s),
			deps.Broadcast,
		)
	})
}
