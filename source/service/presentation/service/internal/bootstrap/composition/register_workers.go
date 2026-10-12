package composition

import (
	ghblobreader "naokiagents/service/adapters/naokifileblobreader/github"
	outboundemail "naokiagents/service/adapters/outbound/email"
	outboundslack "naokiagents/service/adapters/outbound/slack"
	outboundticket "naokiagents/service/adapters/outbound/ticket"
	smokeorch "naokiagents/service/adapters/workers/naokifileevaluation/smokeorch"
	"naokiagents/service/core/application/interfaces"
	agentloophatsu "naokiagents/service/core/application/services/agentloop/engines/hatsu"
	"naokiagents/service/core/application/services/dependencyanalyzer"
	"naokiagents/service/core/application/services/jobreadiness"
	notifiersvc "naokiagents/service/core/application/services/notifier"
	ticketnotifier "naokiagents/service/core/application/services/notifier/ticket"
	declaredreqs "naokiagents/service/core/application/services/projects"
	"naokiagents/service/core/application/services/promptresolver"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	resolverepofile "naokiagents/service/core/application/services/workspace"
	bootenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/boot"
	outboundcheck "naokiagents/service/core/application/usecases/outbound/check"
	applycodereview "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/apply"
	finalizecodereview "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/finalize"
	processcodereview "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/process"
	publishcodereview "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/publish"
	applydecomposition "naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/apply"
	processdecomposition "naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/process"
	processticketactions "naokiagents/service/core/application/usecases/tickets/capabilities/ticketactions/process"
	applyevaluation "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/apply"
	processevaluation "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/process"
	applyexecution "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/apply"
	processexecution "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process"
	publishexecution "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/publish"
	repoinitprocess "naokiagents/service/core/application/usecases/vcs/capabilities/repositoryinitialization/process"
	buildimage "naokiagents/service/core/application/usecases/workspace/capabilities/images/build"
	smokerepoimage "naokiagents/service/core/application/usecases/workspace/capabilities/images/smoke"
	commitvolatile "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/commit"
	naokifileeval "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/evaluation"
	naokifileagentuc "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/run"
	evaluaterepouc "naokiagents/service/core/application/usecases/workspace/capabilities/repository/evaluate"
	finalizerepoeval "naokiagents/service/core/application/usecases/workspace/capabilities/repository/finalize"
	wsbootstrap "naokiagents/service/core/application/usecases/workspace/capabilities/runtime/bootstrap"
	wsshellsteps "naokiagents/service/core/application/usecases/workspace/capabilities/runtime/shellsteps"
	persistvirtual "naokiagents/service/core/application/usecases/workspace/resources/drafts/persist"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/outbound"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
)

// WorkerRegisterDeps holds singletons required to register worker pipeline use cases.
type WorkerRegisterDeps struct {
	RegisterDeps

	// Ecosystem, VCSRegistry, WebSearch, WebFetch and SMTPOutboundFrom are NOT
	// redeclared here, on purpose. RegisterDeps already carries all five, and a
	// field of the same name at this depth shadows it: the selector deps.X then
	// reads the shadow, which the construction site may never have filled.
	//
	// That is not hypothetical. Ecosystem was declared here and never set, so the
	// guard below read nil in every deployment and this whole function returned
	// early — SmokeResolve failed at boot on workspace.Service, with the entire
	// unit battery green. One field, one place that sets it.

	WorkerActivity interfaces.WorkerActivityService
	ImageBuilder   output.ImageBuilder
	ImageSmoker    output.ImageSmoker
	BlobReader     output.NaokifileBlobReader

	Jobs config.JobsConfig

	ApplicationBaseURL   string
	SMTPOutboundNotifyTo string
	EmailSender          output.EmailSender
	SlackIntegration     output.SlackIntegrationRepository

	PodDriverMode  string
	OCIRegistry    string
	ImageBuildImpl string
}

// RegisterWorkerUseCases registers org-scoped services and use cases consumed by background workers.
func RegisterWorkerUseCases(app *App, deps WorkerRegisterDeps) {
	registerWorkerOutboundUseCases(app, deps)

	if deps.VCSRegistry == nil || deps.Ecosystem == nil {
		return
	}

	if deps.BlobReader == nil {
		deps.BlobReader = ghblobreader.NewReader(deps.VCSRegistry)
	}

	AddScoped(app, func(r di.Resolver) (interfaces.JobReadinessService, error) {
		return jobreadiness.New(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			deps.Platform.RepoImageBuild,
		), nil
	})

	AddScoped(app, func(r di.Resolver) (resolverepofile.Service, error) {
		return resolverepofile.NewService(deps.Platform.VCSRepository, deps.BlobReader, deps.Platform.Naokifile), nil
	})

	registerWorkerWorkspaceUseCases(app, deps)

	if !deps.JobsEnabled {
		return
	}

	registerWorkerTicketPipelineUseCases(app, deps)

}

func registerWorkerWorkspaceUseCases(app *App, deps WorkerRegisterDeps) {
	AddScoped(app, func(r di.Resolver) (*buildimage.UseCase, error) {
		return buildimage.NewUseCase(deps.ImageBuilder, deps.Logger), nil
	})
	AddScoped(app, func(r di.Resolver) (*evaluaterepouc.UseCase, error) {
		return evaluaterepouc.NewUseCase(
			di.MustGet[resolverepofile.Service](r),
			deps.Parser,
			di.MustGet[*buildimage.UseCase](r),
			deps.Logger,
		), nil
	})

	AddScoped(app, func(r di.Resolver) (*finalizerepoeval.UseCase, error) {
		var smokeOrch finalizerepoeval.SmokeRunner
		if deps.ImageSmoker != nil {
			smokeImageUC := smokerepoimage.NewUseCase(deps.ImageSmoker, deps.Platform.RepoImageBuild, nil)
			smokeOrch = smokeorch.New(
				deps.Platform.VCSRepository,
				di.MustGet[output.VCSRepositoryLinkRepository](r),
				deps.VCSRegistry,
				di.MustGet[declaredreqs.Service](r),
				deps.Platform.RepoImageBuild,
				smokeImageUC,
				deps.Logger,
				nil,
			)
		}
		return finalizerepoeval.NewUseCase(deps.Platform.RepoImageBuild, smokeOrch), nil
	})

	AddScoped(app, func(r di.Resolver) (*persistvirtual.UseCase, error) {
		return persistvirtual.New(deps.Platform.Naokifile), nil
	})

	AddScoped(app, func(r di.Resolver) (*commitvolatile.UseCase, error) {
		return commitvolatile.NewUseCase(
			deps.Parser,
			di.MustGet[*persistvirtual.UseCase](r),
			di.MustGet[*evaluaterepouc.UseCase](r),
			di.MustGet[*finalizerepoeval.UseCase](r),
		), nil
	})

	naokiModel := deps.Jobs.ModelFor(job.KindNaokifileEvaluation)
	AddScoped(app, func(r di.Resolver) (*naokifileagentuc.UseCase, error) {
		loop := newTrackedAgentLoop(agentloophatsu.Config{Model: naokiModel}, deps.Logger, di.MustGet[output.LLMUsageRepository](r), deps.PricingCatalog, di.MustGet[interfaces.MonthlyLLMLimitService](r))
		agent := naokifileagentuc.NewUseCase(
			deps.Ecosystem,
			deps.Platform.VCSRepository,
			deps.VCSRegistry,
			deps.Platform.Naokifile,
			loop,
			deps.LLMRegistry.StrictRoutingClient(),
			deps.Parser,
			deps.WebSearch,
			deps.WebFetch,
			di.MustGet[*commitvolatile.UseCase](r),
			naokifileagentuc.Config{MaxSetFailures: naokifileagentuc.DefaultMaxSetFailures},
		)
		// Memory is optional: without the service the agent runs as it always did.
		if mem, err := di.Get[interfaces.NaokifileMemoryService](r); err == nil {
			agent.WithMemory(mem)
		}
		return agent, nil
	})

	AddScoped(app, func(r di.Resolver) (*naokifileeval.UseCase, error) {
		agent := di.MustGet[*naokifileagentuc.UseCase](r)
		// The agent also writes the repository profile after a success; it
		// does nothing when memory is not wired.
		return naokifileeval.NewUseCase(
			di.MustGet[*evaluaterepouc.UseCase](r),
			di.MustGet[*finalizerepoeval.UseCase](r),
			agent,
			deps.Logger,
		).WithProfiler(agent), nil
	})

	AddScoped(app, func(r di.Resolver) (*wsbootstrap.UseCase, error) {
		return wsbootstrap.NewUseCase(deps.Ecosystem), nil
	})
	AddScoped(app, func(r di.Resolver) (*wsshellsteps.UseCase, error) {
		return wsshellsteps.NewUseCase(), nil
	})

	AddScoped(app, func(r di.Resolver) (*repoinitprocess.UseCase, error) {
		var evalEnq *ticketmove.EvalEnqueuer
		if deps.JobsEnabled {
			evalEnq = ticketmove.NewEvalEnqueuer(
				di.MustGet[output.TicketRepository](r),
				di.MustGet[output.TicketAgentRepository](r),
				di.MustGet[output.TicketTrackerRepository](r),
				di.MustGet[output.VCSRepositoryLinkRepository](r),
				deps.JobDispatch,
				deps.JobsAgentic,
			)
		}
		return repoinitprocess.NewUseCase(
			deps.Platform.Template,
			deps.Platform.VCSInstallation,
			deps.VCSRegistry,
			deps.Parser,
			di.MustGet[*buildimage.UseCase](r),
			di.MustGet[*wsbootstrap.UseCase](r),
			di.MustGet[*wsshellsteps.UseCase](r),
			deps.Platform.VCSRepository,
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			deps.Platform.Naokifile,
			deps.TxMgr,
			deps.JobDispatch,
			deps.Logger,
			evalEnq,
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
		).WithSetups(di.MustGet[output.VCSLinkSetupRepository](r), deps.Broadcast), nil
	})
}

func registerWorkerTicketPipelineUseCases(app *App, deps WorkerRegisterDeps) {
	evalModel := deps.Jobs.ModelFor(job.KindEvaluation)
	AddScoped(app, func(r di.Resolver) (*processevaluation.UseCase, error) {
		loop := newTrackedAgentLoop(agentloophatsu.Config{Model: evalModel}, deps.Logger, di.MustGet[output.LLMUsageRepository](r), deps.PricingCatalog, di.MustGet[interfaces.MonthlyLLMLimitService](r))
		return processevaluation.NewUseCase(
			deps.Ecosystem,
			di.MustGet[output.EnvironmentRepository](r),
			di.MustGet[interfaces.EnvironmentLifecycleService](r),
			di.MustGet[*bootenvironment.UseCase](r),
			deps.VCSRegistry,
			loop,
			deps.Broadcast,
			deps.WorkerActivity,
			deps.LLMRegistry.StrictRoutingClient(),
			deps.WebSearch,
			deps.WebFetch,
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketEventRepository](r),
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			deps.Platform.VCSInstallation,
			di.MustGet[ticketmove.TicketMoveService](r),
			di.MustGet[dependencyanalyzer.Service](r),
			di.MustGet[promptresolver.Service](r),
			di.MustGet[*wsshellsteps.UseCase](r),
			deps.Platform.RepoImageBuild,
		).WithLogger(deps.Logger).WithMCP(mcpProviderIfEnabled(deps), mcpServersIfEnabled(deps, r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*applyevaluation.UseCase, error) {
		return applyevaluation.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[interfaces.TicketEventAppendService](r),
			deps.JobDispatch,
			deps.Broadcast,
			di.MustGet[ticketmove.TicketMoveService](r),
			applyevaluation.Config{},
		), nil
	})

	decompModel := deps.Jobs.ModelFor(job.KindDecomposition)
	AddScoped(app, func(r di.Resolver) (*processdecomposition.UseCase, error) {
		return processdecomposition.NewUseCase(
			deps.LLMRegistry.StrictRoutingClient(),
			di.MustGet[interfaces.MeteredCompleter](r),
			deps.Broadcast,
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			di.MustGet[output.TicketEventRepository](r),
			di.MustGet[promptresolver.Service](r),
			processdecomposition.Config{Model: decompModel},
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*applydecomposition.UseCase, error) {
		return applydecomposition.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketAgentRepository](r),
			di.MustGet[interfaces.TicketEventAppendService](r),
			deps.JobDispatch,
			deps.Broadcast,
			di.MustGet[ticketmove.TicketMoveService](r),
			applydecomposition.Config{},
		), nil
	})

	execModel := deps.Jobs.ModelFor(job.KindExecution)
	AddScoped(app, func(r di.Resolver) (*processexecution.UseCase, error) {
		wallClock, err := config.LiveExecutionWallClock()
		if err != nil {
			return nil, err
		}
		loop := newTrackedAgentLoop(agentloophatsu.Config{
			Model:                    execModel,
			MaxTokens:                deps.Jobs.Execution.MaxTokens,
			MaxIterations:            deps.Jobs.Execution.MaxIterations,
			MaxWallClock:             wallClock,
			ReusablePrefix:           true,
			CompactionThresholdBytes: 200_000,
			KeepRecentToolResults:    8,
		}, deps.Logger, di.MustGet[output.LLMUsageRepository](r), deps.PricingCatalog, di.MustGet[interfaces.MonthlyLLMLimitService](r))
		return processexecution.NewUseCase(
			deps.Ecosystem,
			di.MustGet[output.EnvironmentRepository](r),
			di.MustGet[interfaces.EnvironmentLifecycleService](r),
			di.MustGet[*bootenvironment.UseCase](r),
			deps.VCSRegistry,
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			deps.Platform.VCSInstallation,
			deps.Platform.RepoImageBuild,
			di.MustGet[output.TicketEventRepository](r),
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[resolverepofile.Service](r),
			deps.Parser,
			di.MustGet[declaredreqs.Service](r),
			loop,
			deps.Broadcast,
			deps.WorkerActivity,
			deps.LLMRegistry.StrictRoutingClient(),
			deps.WebSearch,
			deps.WebFetch,
			di.MustGet[*wsshellsteps.UseCase](r),
			di.MustGet[ticketmove.TicketMoveService](r),
			di.MustGet[promptresolver.Service](r),
			di.MustGet[dependencyanalyzer.Service](r),
		).WithLogger(deps.Logger).
			WithRuntimeSettings(deps.Platform.OrgRuntimeSettings).
			WithNaokifileBuild(di.MustGet[*buildimage.UseCase](r).ToolBuildFunc(deps.Logger)).
			WithMCP(mcpProviderIfEnabled(deps), mcpServersIfEnabled(deps, r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*applyexecution.UseCase, error) {
		return applyexecution.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketEventRepository](r),
			di.MustGet[interfaces.TicketEventAppendService](r),
			deps.Broadcast,
			di.MustGet[ticketmove.TicketMoveService](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*publishexecution.UseCase, error) {
		return publishexecution.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			deps.VCSRegistry,
			deps.JobDispatch,
			deps.Broadcast,
			di.MustGet[ticketmove.TicketMoveService](r),
			di.MustGet[dependencyanalyzer.Service](r),
		).WithCodeReviewEnabled(deps.Jobs.CodeReview.Enabled), nil
	})
	AddScoped(app, func(r di.Resolver) (*processticketactions.UseCase, error) {
		return processticketactions.NewUseCase(
			di.MustGet[output.ActionRunRepository](r),
			deps.SupabaseIntegrationService,
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			deps.VCSRegistry,
		), nil
	})

	crModel := deps.Jobs.ModelFor(job.KindCodeReview)
	AddScoped(app, func(r di.Resolver) (*processcodereview.UseCase, error) {
		loop := newTrackedAgentLoop(agentloophatsu.Config{Model: crModel}, deps.Logger, di.MustGet[output.LLMUsageRepository](r), deps.PricingCatalog, di.MustGet[interfaces.MonthlyLLMLimitService](r))
		return processcodereview.NewUseCase(
			deps.VCSRegistry,
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			loop,
			deps.Broadcast,
			deps.WorkerActivity,
			deps.LLMRegistry.StrictRoutingClient(),
			deps.WebSearch,
			deps.WebFetch,
			di.MustGet[ticketmove.TicketMoveService](r),
			processcodereview.Config{Threshold: deps.Jobs.CodeReview.Threshold},
		).WithMCP(mcpProviderIfEnabled(deps), mcpServersIfEnabled(deps, r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*applycodereview.UseCase, error) {
		return applycodereview.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[interfaces.TicketEventAppendService](r),
			deps.Broadcast,
			di.MustGet[ticketmove.TicketMoveService](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*publishcodereview.UseCase, error) {
		return publishcodereview.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			deps.VCSRegistry,
			deps.Broadcast,
			deps.Jobs.CodeReview.AutoMerge,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*finalizecodereview.UseCase, error) {
		uc := finalizecodereview.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[ticketmove.TicketMoveService](r),
			deps.Jobs.CodeReview.AutoMerge,
		).WithLogger(deps.Logger)
		if deps.JobDispatch != nil {
			uc = uc.WithActionRuns(
				di.MustGet[output.ActionRunRepository](r),
				di.MustGet[output.ActionBindingRepository](r),
				deps.JobDispatch,
			)
		}
		return uc, nil
	})
}

func registerWorkerOutboundUseCases(app *App, deps WorkerRegisterDeps) {
	AddScoped(app, func(r di.Resolver) (*outboundcheck.UseCase, error) {
		channels := []notifiersvc.Channel{
			{Label: "ticket", Impl: outboundticket.New(di.MustGet[output.TicketRepository](r))},
		}
		if deps.EmailSender != nil {
			channels = append(channels, notifiersvc.Channel{
				Label: "email",
				Impl:  outboundemail.New(deps.EmailSender, deps.SMTPOutboundFrom),
			})
		}
		if deps.SlackIntegration != nil {
			channels = append(channels, notifiersvc.Channel{
				Label: "slack",
				Impl:  outboundslack.New(nil),
			})
		}
		ticketAudience := ticketnotifier.NewAudienceResolver(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.ProjectMemberRepository](r),
			di.MustGet[output.PermissionEnforcer](r),
			deps.Platform.Account,
			ticketnotifier.AudienceConfig{FallbackEmail: deps.SMTPOutboundNotifyTo},
		).WithSlack(deps.SlackIntegration)
		notifierSvc := notifiersvc.NewService(channels,
			map[outbound.ScopeKind]notifiersvc.AudienceResolver{
				outbound.ScopeTicket: ticketAudience,
			},
			map[outbound.ScopeKind]notifiersvc.AuditRecorder{
				outbound.ScopeTicket: ticketnotifier.NewAuditRecorder(di.MustGet[interfaces.TicketEventAppendService](r)),
			},
		)
		planners := map[outbound.ScopeKind]output.OutboundScopePlanner{
			outbound.ScopeTicket: ticketnotifier.NewPlanner(di.MustGet[output.TicketRepository](r), deps.ApplicationBaseURL),
		}
		return outboundcheck.NewUseCase(notifierSvc, planners), nil
	})
}

// mcpProviderIfEnabled returns the MCP provider only when the kill-switch
// is on; nil disables the meta-tools in the loop (see UseCase.WithMCP).
func mcpProviderIfEnabled(deps WorkerRegisterDeps) output.MCPProvider {
	if !deps.MCPEnabled {
		return nil
	}
	return deps.MCPProvider
}

// mcpServersIfEnabled resolves the scoped MCP servers service only when
// the kill-switch is on; nil skips resolution entirely when disabled.
func mcpServersIfEnabled(deps WorkerRegisterDeps, r di.Resolver) interfaces.MCPServersService {
	if !deps.MCPEnabled {
		return nil
	}
	return di.MustGet[interfaces.MCPServersService](r)
}
