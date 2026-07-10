package composition

import (
	ghblobreader "naokiagents/service/adapters/naokifileblobreader/github"
	outboundemail "naokiagents/service/adapters/outbound/email"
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

	EnvironmentsProviderMode string
	OCIRegistry              string
	ImageBuildImpl           string
}

// RegisterWorkerUseCases registers org-scoped services and use cases consumed by background workers.
func RegisterWorkerUseCases(app *App, deps WorkerRegisterDeps) {
	c := app.Container()

	registerWorkerOutboundUseCases(c, deps)

	if !deps.JobsEnabled || deps.VCSRegistry == nil || deps.EnvironmentsProvider == nil {
		return
	}

	if deps.BlobReader == nil {
		deps.BlobReader = ghblobreader.NewReader(deps.VCSRegistry)
	}

	di.Register(c, di.Scoped, func(s *di.Scope) interfaces.JobReadinessService {
		return jobreadiness.New(
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.VCSRepositoryLinkRepository](s),
			deps.Platform.RepoImageBuild,
		)
	})

	di.Register(c, di.Scoped, func(s *di.Scope) resolverepofile.Service {
		return resolverepofile.NewService(deps.Platform.VCSRepository, deps.BlobReader, deps.Platform.Naokifile)
	})

	registerWorkerWorkspaceUseCases(c, deps)
	registerWorkerTicketPipelineUseCases(c, deps)

	di.Register(c, di.Scoped, func(s *di.Scope) *createbacklog.UseCase {
		return createbacklog.NewUseCase(
			di.Resolve[*createproject.UseCase](s),
			di.Resolve[*createticket.UseCase](s),
			di.Resolve[*createagent.UseCase](s),
			di.Resolve[*createskill.UseCase](s),
			di.Resolve[*linkagentskill.UseCase](s),
			di.Resolve[*mcplink.UseCase](s),
			di.Resolve[output.TicketTrackerRepository](s),
			deps.Platform.Template,
			di.Resolve[*initializerepo.UseCase](s),
		)
	})
}

func registerWorkerWorkspaceUseCases(c *di.Container, deps WorkerRegisterDeps) {
	di.Register(c, di.Scoped, func(s *di.Scope) *buildimage.UseCase {
		return buildimage.NewUseCase(deps.ImageBuilder, deps.Logger)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *evaluaterepouc.UseCase {
		return evaluaterepouc.NewUseCase(
			di.Resolve[resolverepofile.Service](s),
			deps.Parser,
			di.Resolve[*buildimage.UseCase](s),
			deps.Logger,
		)
	})

	di.Register(c, di.Scoped, func(s *di.Scope) *finalizerepoeval.UseCase {
		var smokeOrch finalizerepoeval.SmokeRunner
		if deps.ImageSmoker != nil {
			smokeImageUC := smokerepoimage.NewUseCase(deps.ImageSmoker, deps.Platform.RepoImageBuild, nil)
			smokeOrch = smokeorch.New(
				deps.Platform.VCSRepository,
				di.Resolve[output.VCSRepositoryLinkRepository](s),
				deps.VCSRegistry,
				di.Resolve[output.ProjectEnvRepository](s),
				di.Resolve[declaredreqs.Service](s),
				deps.Platform.RepoImageBuild,
				smokeImageUC,
				deps.Logger,
				nil,
			)
		}
		return finalizerepoeval.NewUseCase(deps.Platform.RepoImageBuild, smokeOrch)
	})

	di.Register(c, di.Scoped, func(s *di.Scope) *persistvirtual.UseCase {
		return persistvirtual.New(deps.Platform.Naokifile)
	})

	di.Register(c, di.Scoped, func(s *di.Scope) *commitvolatile.UseCase {
		return commitvolatile.NewUseCase(
			deps.Parser,
			di.Resolve[*persistvirtual.UseCase](s),
			di.Resolve[*evaluaterepouc.UseCase](s),
			di.Resolve[*finalizerepoeval.UseCase](s),
		)
	})

	naokiModel := deps.Jobs.ModelFor(job.KindNaokifileEvaluation)
	di.Register(c, di.Scoped, func(s *di.Scope) *naokifileagentuc.UseCase {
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
			di.Resolve[*commitvolatile.UseCase](s),
			naokifileagentuc.Config{MaxSetFailures: naokifileagentuc.DefaultMaxSetFailures},
		)
	})

	di.Register(c, di.Scoped, func(s *di.Scope) *naokifileeval.UseCase {
		return naokifileeval.NewUseCase(
			di.Resolve[*evaluaterepouc.UseCase](s),
			di.Resolve[*finalizerepoeval.UseCase](s),
			di.Resolve[*naokifileagentuc.UseCase](s),
			deps.Logger,
		)
	})

	di.Register(c, di.Scoped, func(s *di.Scope) *wsbootstrap.UseCase {
		return wsbootstrap.NewUseCase(deps.EnvironmentsProvider)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *wsshellsteps.UseCase {
		return wsshellsteps.NewUseCase()
	})

	di.Register(c, di.Scoped, func(s *di.Scope) *repoinitprocess.UseCase {
		var evalEnq *ticketmove.EvalEnqueuer
		if deps.JobsEnabled {
			evalEnq = ticketmove.NewEvalEnqueuer(
				di.Resolve[output.TicketRepository](s),
				di.Resolve[output.TicketAgentRepository](s),
				di.Resolve[output.TicketTrackerRepository](s),
				di.Resolve[output.VCSRepositoryLinkRepository](s),
				deps.JobDispatch,
			)
		}
		return repoinitprocess.NewUseCase(
			deps.Platform.Template,
			deps.Platform.VCSInstallation,
			deps.VCSRegistry,
			deps.Parser,
			di.Resolve[*buildimage.UseCase](s),
			di.Resolve[*wsbootstrap.UseCase](s),
			di.Resolve[*wsshellsteps.UseCase](s),
			deps.Platform.VCSRepository,
			di.Resolve[output.VCSRepositoryLinkRepository](s),
			deps.TxMgr,
			deps.JobDispatch,
			deps.Logger,
			evalEnq,
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketTrackerRepository](s),
		)
	})
}

func registerWorkerTicketPipelineUseCases(c *di.Container, deps WorkerRegisterDeps) {
	evalModel := deps.Jobs.ModelFor(job.KindEvaluation)
	di.Register(c, di.Scoped, func(s *di.Scope) *processevaluation.UseCase {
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
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.TicketEventRepository](s),
			di.Resolve[output.ProjectRepository](s),
			di.Resolve[output.VCSRepositoryLinkRepository](s),
			deps.Platform.VCSInstallation,
			di.Resolve[ticketmove.TicketMoveService](s),
			di.Resolve[dependencyanalyzer.Service](s),
			di.Resolve[promptresolver.Service](s),
			di.Resolve[*wsshellsteps.UseCase](s),
		).WithLogger(deps.Logger).WithMCP(mcpProviderIfEnabled(deps), mcpServersIfEnabled(deps, s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *applyevaluation.UseCase {
		return applyevaluation.NewUseCase(
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[interfaces.TicketEventAppendService](s),
			deps.JobDispatch,
			deps.Broadcast,
			di.Resolve[ticketmove.TicketMoveService](s),
			applyevaluation.Config{},
		)
	})

	decompModel := deps.Jobs.ModelFor(job.KindDecomposition)
	di.Register(c, di.Scoped, func(s *di.Scope) *processdecomposition.UseCase {
		return processdecomposition.NewUseCase(
			deps.LLMRegistry.ClientForModel(decompModel),
			deps.Broadcast,
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.VCSRepositoryLinkRepository](s),
			di.Resolve[output.TicketEventRepository](s),
			di.Resolve[promptresolver.Service](s),
			processdecomposition.Config{Model: decompModel},
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *applydecomposition.UseCase {
		return applydecomposition.NewUseCase(
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.TicketAgentRepository](s),
			di.Resolve[interfaces.TicketEventAppendService](s),
			deps.JobDispatch,
			deps.Broadcast,
			di.Resolve[ticketmove.TicketMoveService](s),
			applydecomposition.Config{},
		)
	})

	execModel := deps.Jobs.ModelFor(job.KindExecution)
	di.Register(c, di.Scoped, func(s *di.Scope) *processexecution.UseCase {
		loop := agentloophatsu.New(agentloophatsu.Config{
			Model:                    execModel,
			MaxTokens:                deps.Jobs.Execution.MaxTokens,
			MaxIterations:            deps.Jobs.Execution.MaxIterations,
			MaxWallClock:             deps.Jobs.Execution.MaxWallClock,
			ReusablePrefix:           true,
			CompactionThresholdBytes: 200_000,
			KeepRecentToolResults:    8,
		}, deps.Logger)
		return processexecution.NewUseCase(
			deps.EnvironmentsProvider,
			deps.VCSRegistry,
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.VCSRepositoryLinkRepository](s),
			deps.Platform.VCSInstallation,
			deps.Platform.RepoImageBuild,
			di.Resolve[output.TicketEventRepository](s),
			di.Resolve[output.ProjectRepository](s),
			di.Resolve[resolverepofile.Service](s),
			deps.Parser,
			di.Resolve[declaredreqs.Service](s),
			di.Resolve[output.ProjectEnvRepository](s),
			loop,
			deps.Broadcast,
			deps.WorkerActivity,
			deps.LLMRegistry.ClientForModel(execModel),
			deps.WebSearch,
			deps.WebFetch,
			di.Resolve[*wsshellsteps.UseCase](s),
			di.Resolve[ticketmove.TicketMoveService](s),
			di.Resolve[promptresolver.Service](s),
			di.Resolve[dependencyanalyzer.Service](s),
		).WithLogger(deps.Logger).WithMCP(mcpProviderIfEnabled(deps), mcpServersIfEnabled(deps, s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *applyexecution.UseCase {
		return applyexecution.NewUseCase(
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.TicketEventRepository](s),
			di.Resolve[interfaces.TicketEventAppendService](s),
			deps.Broadcast,
			di.Resolve[ticketmove.TicketMoveService](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *publishexecution.UseCase {
		return publishexecution.NewUseCase(
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketTrackerRepository](s),
			deps.VCSRegistry,
			deps.JobDispatch,
			deps.Broadcast,
			di.Resolve[ticketmove.TicketMoveService](s),
			di.Resolve[dependencyanalyzer.Service](s),
		).WithCodeReviewEnabled(deps.Jobs.CodeReview.Enabled)
	})

	crModel := deps.Jobs.ModelFor(job.KindCodeReview)
	di.Register(c, di.Scoped, func(s *di.Scope) *processcodereview.UseCase {
		loop := agentloophatsu.New(agentloophatsu.Config{Model: crModel}, deps.Logger)
		return processcodereview.NewUseCase(
			deps.VCSRegistry,
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketTrackerRepository](s),
			loop,
			deps.Broadcast,
			deps.WorkerActivity,
			deps.LLMRegistry.ClientForModel(crModel),
			deps.WebSearch,
			deps.WebFetch,
			di.Resolve[ticketmove.TicketMoveService](s),
			processcodereview.Config{Threshold: deps.Jobs.CodeReview.Threshold},
		).WithMCP(mcpProviderIfEnabled(deps), mcpServersIfEnabled(deps, s))
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *applycodereview.UseCase {
		return applycodereview.NewUseCase(
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[interfaces.TicketEventAppendService](s),
			deps.Broadcast,
			di.Resolve[ticketmove.TicketMoveService](s),
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *publishcodereview.UseCase {
		return publishcodereview.NewUseCase(
			di.Resolve[output.TicketRepository](s),
			deps.VCSRegistry,
			deps.Broadcast,
			deps.Jobs.CodeReview.AutoMerge,
		)
	})
	di.Register(c, di.Scoped, func(s *di.Scope) *finalizecodereview.UseCase {
		return finalizecodereview.NewUseCase(
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[ticketmove.TicketMoveService](s),
			deps.Jobs.CodeReview.AutoMerge,
		).WithLogger(deps.Logger)
	})
}

func registerWorkerOutboundUseCases(c *di.Container, deps WorkerRegisterDeps) {
	di.Register(c, di.Scoped, func(s *di.Scope) *outboundcheck.UseCase {
		channels := []notifiersvc.Channel{
			{Label: "ticket", Impl: outboundticket.New(di.Resolve[output.TicketRepository](s))},
		}
		if deps.EmailSender != nil {
			channels = append(channels, notifiersvc.Channel{
				Label: "email",
				Impl:  outboundemail.New(deps.EmailSender, deps.SMTPOutboundFrom),
			})
		}
		ticketAudience := ticketnotifier.NewAudienceResolver(
			di.Resolve[output.TicketRepository](s),
			di.Resolve[output.TicketTrackerRepository](s),
			di.Resolve[output.ProjectMemberRepository](s),
			di.Resolve[output.PermissionEnforcer](s),
			deps.Platform.Account,
			ticketnotifier.AudienceConfig{FallbackEmail: deps.SMTPOutboundNotifyTo},
		)
		notifierSvc := notifiersvc.NewService(channels,
			map[outbound.ScopeKind]notifiersvc.AudienceResolver{
				outbound.ScopeTicket: ticketAudience,
			},
			map[outbound.ScopeKind]notifiersvc.AuditRecorder{
				outbound.ScopeTicket: ticketnotifier.NewAuditRecorder(di.Resolve[interfaces.TicketEventAppendService](s)),
			},
		)
		planners := map[outbound.ScopeKind]output.OutboundScopePlanner{
			outbound.ScopeTicket: ticketnotifier.NewPlanner(di.Resolve[output.TicketRepository](s), deps.ApplicationBaseURL),
		}
		return outboundcheck.NewUseCase(notifierSvc, planners)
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
func mcpServersIfEnabled(deps WorkerRegisterDeps, s *di.Scope) interfaces.MCPServersService {
	if !deps.MCPEnabled {
		return nil
	}
	return di.Resolve[interfaces.MCPServersService](s)
}
