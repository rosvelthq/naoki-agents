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
	createagent "naokiagents/service/core/application/usecases/organizations/resources/agents/create"
	linkagentskill "naokiagents/service/core/application/usecases/organizations/resources/agents/linkskill"
	createskill "naokiagents/service/core/application/usecases/organizations/resources/skills/create"
	outboundcheck "naokiagents/service/core/application/usecases/outbound/check"
	createbacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/create"
	mcplink "naokiagents/service/core/application/usecases/projects/resources/mcpservers/link"
	createproject "naokiagents/service/core/application/usecases/projects/resources/projects/create"
	applycodereview "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/apply"
	finalizecodereview "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/finalize"
	processcodereview "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/process"
	publishcodereview "naokiagents/service/core/application/usecases/tickets/capabilities/codereview/publish"
	applydecomposition "naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/apply"
	processdecomposition "naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/process"
	applyevaluation "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/apply"
	processevaluation "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsevaluation/process"
	applyexecution "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/apply"
	processexecution "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process"
	publishexecution "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/publish"
	createticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/create"
	repoinitprocess "naokiagents/service/core/application/usecases/vcs/capabilities/repositoryinitialization/process"
	initializerepo "naokiagents/service/core/application/usecases/vcs/resources/repositories/initialize"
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

	VCSRegistry          output.VCSProviderRegistry
	EnvironmentsProvider output.EnvironmentsProvider
	WorkerActivity       interfaces.WorkerActivityService
	WebSearch            output.WebSearchProvider
	WebFetch             output.WebFetchProvider
	ImageBuilder         output.ImageBuilder
	ImageSmoker          output.ImageSmoker
	BlobReader           output.NaokifileBlobReader

	Jobs config.JobsConfig

	ApplicationBaseURL   string
	SMTPOutboundFrom     string
	SMTPOutboundNotifyTo string
	EmailSender          output.EmailSender
	SlackIntegration     output.SlackIntegrationRepository

	EnvironmentsProviderMode string
	OCIRegistry              string
	ImageBuildImpl           string
}

// RegisterWorkerUseCases registers org-scoped services and use cases consumed by background workers.
func RegisterWorkerUseCases(app *App, deps WorkerRegisterDeps) {
	registerWorkerOutboundUseCases(app, deps)

	if !deps.JobsEnabled || deps.VCSRegistry == nil || deps.EnvironmentsProvider == nil {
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
	registerWorkerTicketPipelineUseCases(app, deps)

	AddScoped(app, func(r di.Resolver) (*createbacklog.UseCase, error) {
		return createbacklog.NewUseCase(
			di.MustGet[*createproject.UseCase](r),
			di.MustGet[*createticket.UseCase](r),
			di.MustGet[*createagent.UseCase](r),
			di.MustGet[*createskill.UseCase](r),
			di.MustGet[*linkagentskill.UseCase](r),
			di.MustGet[*mcplink.UseCase](r),
			di.MustGet[output.TicketTrackerRepository](r),
			deps.Platform.Template,
			di.MustGet[*initializerepo.UseCase](r),
		), nil
	})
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
		loop := agentloophatsu.New(agentloophatsu.Config{Model: naokiModel}, deps.Logger)
		return naokifileagentuc.NewUseCase(
			deps.EnvironmentsProvider,
			deps.Platform.VCSRepository,
			deps.VCSRegistry,
			deps.Platform.Naokifile,
			loop,
			deps.LLMRegistry.ClientForModel(naokiModel),
			deps.Parser,
			deps.WebSearch,
			deps.WebFetch,
			di.MustGet[*commitvolatile.UseCase](r),
			naokifileagentuc.Config{MaxSetFailures: naokifileagentuc.DefaultMaxSetFailures},
		), nil
	})

	AddScoped(app, func(r di.Resolver) (*naokifileeval.UseCase, error) {
		return naokifileeval.NewUseCase(
			di.MustGet[*evaluaterepouc.UseCase](r),
			di.MustGet[*finalizerepoeval.UseCase](r),
			di.MustGet[*naokifileagentuc.UseCase](r),
			deps.Logger,
		), nil
	})

	AddScoped(app, func(r di.Resolver) (*wsbootstrap.UseCase, error) {
		return wsbootstrap.NewUseCase(deps.EnvironmentsProvider), nil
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
			deps.TxMgr,
			deps.JobDispatch,
			deps.Logger,
			evalEnq,
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
		), nil
	})
}

func registerWorkerTicketPipelineUseCases(app *App, deps WorkerRegisterDeps) {
	evalModel := deps.Jobs.ModelFor(job.KindEvaluation)
	AddScoped(app, func(r di.Resolver) (*processevaluation.UseCase, error) {
		loop := agentloophatsu.New(agentloophatsu.Config{Model: evalModel}, deps.Logger)
		return processevaluation.NewUseCase(
			deps.EnvironmentsProvider,
			deps.VCSRegistry,
			loop,
			deps.Broadcast,
			deps.WorkerActivity,
			deps.LLMRegistry.ClientForModel(evalModel),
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
			deps.LLMRegistry.ClientForModel(decompModel),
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
		loop := agentloophatsu.New(agentloophatsu.Config{
			Model:                    execModel,
			MaxTokens:                deps.Jobs.Execution.MaxTokens,
			MaxIterations:            deps.Jobs.Execution.MaxIterations,
			MaxWallClock:             deps.Jobs.Execution.MaxWallClock,
			ReusablePrefix:           true,
			CompactionThresholdBytes: 200_000,
			KeepRecentToolResults:    8,
		}, deps.Logger)
		uc := processexecution.NewUseCase(
			deps.EnvironmentsProvider,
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
			deps.LLMRegistry.ClientForModel(execModel),
			deps.WebSearch,
			deps.WebFetch,
			di.MustGet[*wsshellsteps.UseCase](r),
			di.MustGet[ticketmove.TicketMoveService](r),
			di.MustGet[promptresolver.Service](r),
			di.MustGet[dependencyanalyzer.Service](r),
		).WithLogger(deps.Logger).WithMCP(mcpProviderIfEnabled(deps), mcpServersIfEnabled(deps, r))
		if deps.ImageBuilder != nil {
			uc = uc.WithNaokifilePipeline(di.MustGet[interfaces.NaokifilePipelineService](r))
		}
		return uc, nil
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

	crModel := deps.Jobs.ModelFor(job.KindCodeReview)
	AddScoped(app, func(r di.Resolver) (*processcodereview.UseCase, error) {
		loop := agentloophatsu.New(agentloophatsu.Config{Model: crModel}, deps.Logger)
		return processcodereview.NewUseCase(
			deps.VCSRegistry,
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			loop,
			deps.Broadcast,
			deps.WorkerActivity,
			deps.LLMRegistry.ClientForModel(crModel),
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
		return finalizecodereview.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[ticketmove.TicketMoveService](r),
			deps.Jobs.CodeReview.AutoMerge,
		).WithLogger(deps.Logger), nil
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
