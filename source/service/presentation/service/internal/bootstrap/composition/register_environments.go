package composition

import (
	"time"

	ghblobreader "naokiagents/service/adapters/naokifileblobreader/github"
	environmentrepo "naokiagents/service/adapters/repositories/environmentrepository/postgresql"
	"naokiagents/service/core/application/interfaces"
	agentloophatsu "naokiagents/service/core/application/services/agentloop/engines/hatsu"
	"naokiagents/service/core/application/services/environments/environmentimages"
	environmentlifecycle "naokiagents/service/core/application/services/environments/environmentlifecycle"
	declaredreqs "naokiagents/service/core/application/services/projects"
	resolverepofile "naokiagents/service/core/application/services/workspace"
	wsshellsteps "naokiagents/service/core/application/services/workspace/shellsteps"
	bootenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/boot"
	rebootenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/reboot"
	teardownenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/teardown"
	createenvironment "naokiagents/service/core/application/usecases/orchestrator/resources/environments/create"
	destroyenvironment "naokiagents/service/core/application/usecases/orchestrator/resources/environments/destroy"
	getenvironment "naokiagents/service/core/application/usecases/orchestrator/resources/environments/get"
	listenvironments "naokiagents/service/core/application/usecases/orchestrator/resources/environments/list"
	gitsyncprocess "naokiagents/service/core/application/usecases/tickets/capabilities/gitsync/process"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

func registerEnvironmentUseCases(app *App, deps RegisterDeps, org func(di.Resolver) input.CurrentOrganization) {
	// Nothing here names the legacy driver any more, so the guard names what these
	// registrations actually use. The two are built from the same value — the bridge
	// over the configured driver, nil when there is no driver — so this does not change
	// which deployments register environments; it stops the guard from outliving the
	// dependency it was guarding.
	if deps.Ecosystem == nil {
		return
	}

	AddScoped(app, func(r di.Resolver) (output.EnvironmentRepository, error) {
		return environmentrepo.NewRepository(deps.PG, org(r)), nil
	})
	AddScoped(app, func(r di.Resolver) (interfaces.EnvironmentLifecycleService, error) {
		return environmentlifecycle.NewService(
			di.MustGet[output.EnvironmentRepository](r),
			deps.Ecosystem,
			deps.JobDispatch,
			deps.Broadcast,
			deps.Platform.VCSRepository,
			deps.VCSRegistry,
		), nil
	})
	if deps.VCSRegistry != nil {
		AddScoped(app, func(di.Resolver) (interfaces.WorkspaceShellStepsService, error) {
			return wsshellsteps.NewService(), nil
		})
	}
	if deps.VCSRegistry != nil && !deps.JobsEnabled {
		blobReader := ghblobreader.NewReader(deps.VCSRegistry)
		AddScoped(app, func(di.Resolver) (resolverepofile.Service, error) {
			return resolverepofile.NewService(deps.Platform.VCSRepository, blobReader, deps.Platform.Naokifile), nil
		})
	}

	environmentCfg := createenvironment.Config{
		EnvironmentDomain: deps.EnvironmentDomain,
		PublicBaseURL:     deps.EnvironmentPublicBaseURL,
		TTL:               deps.EnvironmentTTL,
	}
	readCfg := getenvironment.Config{EnvironmentDomain: deps.EnvironmentDomain, PublicBaseURL: deps.EnvironmentPublicBaseURL}
	listCfg := listenvironments.Config{EnvironmentDomain: deps.EnvironmentDomain, PublicBaseURL: deps.EnvironmentPublicBaseURL}

	AddScoped(app, func(r di.Resolver) (interfaces.EnvironmentImagesService, error) {
		return environmentimages.NewService(deps.ImageBuilder, deps.Platform.RepoImageBuild, deps.Platform.JobQueue, deps.JobDispatch), nil
	})
	AddScoped(app, func(r di.Resolver) (*createenvironment.UseCase, error) {
		useCase := createenvironment.NewUseCase(
			environmentCfg,
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			deps.Platform.VCSInstallation,
			deps.VCSRegistry,
			deps.Platform.RepoImageBuild,
			di.MustGet[resolverepofile.Service](r),
			deps.Parser,
			di.MustGet[declaredreqs.Service](r),
			di.MustGet[interfaces.EnvironmentLifecycleService](r),
			di.MustGet[interfaces.EnvironmentImagesService](r),
		)
		if deps.SupabaseIntegrationService != nil && deps.JobDispatch != nil {
			useCase = useCase.WithSupabase(deps.SupabaseIntegrationService, deps.JobDispatch)
		}
		return useCase.WithRuntimeSettings(deps.Platform.OrgRuntimeSettings), nil
	})
	AddScoped(app, func(r di.Resolver) (*bootenvironment.UseCase, error) {
		uc := bootenvironment.NewUseCase(
			bootenvironment.Config{
				EnvironmentDomain: deps.EnvironmentDomain,
				PublicBaseURL:     deps.EnvironmentPublicBaseURL,
			},
			di.MustGet[output.EnvironmentRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			deps.Platform.VCSInstallation,
			deps.VCSRegistry,
			deps.Platform.RepoImageBuild,
			di.MustGet[resolverepofile.Service](r),
			deps.Parser,
			di.MustGet[declaredreqs.Service](r),
			deps.Ecosystem,
			di.MustGet[interfaces.WorkspaceShellStepsService](r),
			deps.Broadcast,
			di.MustGet[interfaces.EnvironmentImagesService](r),
		)
		return uc.WithPreviewLimits(deps.PreviewLimits), nil
	})
	AddScoped(app, func(r di.Resolver) (*getenvironment.UseCase, error) {
		return getenvironment.NewUseCase(readCfg, di.MustGet[output.EnvironmentRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*listenvironments.UseCase, error) {
		return listenvironments.NewUseCase(listCfg, di.MustGet[output.EnvironmentRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*destroyenvironment.UseCase, error) {
		return destroyenvironment.NewUseCase(
			di.MustGet[interfaces.EnvironmentLifecycleService](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*teardownenvironment.UseCase, error) {
		return teardownenvironment.NewUseCase(
			teardownenvironment.Config{TTL: deps.EnvironmentTTL},
			di.MustGet[output.EnvironmentRepository](r),
			di.MustGet[interfaces.EnvironmentLifecycleService](r),
		).WithRuntimeSettings(deps.Platform.OrgRuntimeSettings), nil
	})
	AddScoped(app, func(r di.Resolver) (*rebootenvironment.UseCase, error) {
		return rebootenvironment.NewUseCase(
			rebootenvironment.Config{
				EnvironmentDomain: deps.EnvironmentDomain,
				PublicBaseURL:     deps.EnvironmentPublicBaseURL,
				TTL:               deps.EnvironmentTTL,
			},
			di.MustGet[output.EnvironmentRepository](r),
			di.MustGet[*bootenvironment.UseCase](r),
			di.MustGet[interfaces.EnvironmentLifecycleService](r),
			deps.Broadcast,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*gitsyncprocess.UseCase, error) {
		uc := gitsyncprocess.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.EnvironmentRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			di.MustGet[interfaces.EnvironmentLifecycleService](r),
			di.MustGet[*bootenvironment.UseCase](r),
			deps.VCSRegistry,
			deps.Ecosystem,
		)
		// Phase C: agent resolve on merge_conflict (W3809). Uses default model
		// when job-specific config is not available on this registration path.
		if deps.LLMRegistry != nil && deps.JobsEnabled {
			const (
				maxIter = 24
				maxTok  = 8192
				wall    = 8 * time.Minute
			)
			loop := newTrackedAgentLoop(agentloophatsu.Config{
				MaxTokens:     maxTok,
				MaxIterations: maxIter,
				MaxWallClock:  wall,
			}, deps.Logger, di.MustGet[output.LLMUsageRepository](r), deps.PricingCatalog, di.MustGet[interfaces.MonthlyLLMLimitService](r))
			uc = uc.WithResolve(loop, deps.LLMRegistry.StrictRoutingClient(), "", maxIter, maxTok, wall)
		}
		return uc, nil
	})
}
