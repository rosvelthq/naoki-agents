package wire

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	sendchatmessage "naokiagents/service/core/application/usecases/chat/capabilities/messages/send"
	createbacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/create"
	generatebacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/generate"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
	"naokiagents/service/presentation/service/internal/bootstrap/env"
	"naokiagents/service/presentation/service/internal/bootstrap/llmregistry"

	imagesmokerruntime "naokiagents/service/adapters/imagesmoker/runtime"
	ghblobreader "naokiagents/service/adapters/naokifileblobreader/github"
	outboundemail "naokiagents/service/adapters/outbound/email"
	outboundticket "naokiagents/service/adapters/outbound/ticket"
	pkgworkers "naokiagents/service/adapters/workers"
	codereviewworker "naokiagents/service/adapters/workers/codereview"
	decompositionworker "naokiagents/service/adapters/workers/decomposition"
	emailsender "naokiagents/service/adapters/workers/emailsender"
	evaluationworker "naokiagents/service/adapters/workers/evaluation"
	executionworker "naokiagents/service/adapters/workers/execution"
	naokifileevalworker "naokiagents/service/adapters/workers/naokifileevaluation"
	smokeorch "naokiagents/service/adapters/workers/naokifileevaluation/smokeorch"
	outboundcheckworker "naokiagents/service/adapters/workers/outboundcheck"
	repoinitworker "naokiagents/service/adapters/workers/repositoryinitialization"
	broadcastdecorators "naokiagents/service/core/application/library/broadcast/decorators"
	agentloophatsu "naokiagents/service/core/application/services/agentloop/engines/hatsu"
	assistantplan "naokiagents/service/core/application/services/chat/assistantplan"
	assistantreads "naokiagents/service/core/application/services/chat/assistantreads"
	assistantwrites "naokiagents/service/core/application/services/chat/assistantwrites"
	dependencyanalyzer "naokiagents/service/core/application/services/dependencyanalyzer"
	jobreadiness "naokiagents/service/core/application/services/jobreadiness"
	notifiersvc "naokiagents/service/core/application/services/notifier"
	ticketnotifier "naokiagents/service/core/application/services/notifier/ticket"
	declaredreqs "naokiagents/service/core/application/services/projects"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	workeractivitysvc "naokiagents/service/core/application/services/workeractivity"
	resolverepofile "naokiagents/service/core/application/services/workspace"
	outboundcheck "naokiagents/service/core/application/usecases/outbound/check"
	sendemail "naokiagents/service/core/application/usecases/outbound/sendemail"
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
	updateticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/update"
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
)

func WireWorkers(cfg config.Config, d *dependencies.Dependencies, s *state, workerCtx context.Context) {
	r := d.Repos
	vcsReg := d.Infra.VCSRegistry
	logger := s.logger

	// ── Worker pool ─────────────────────────────────────────────
	jobQueue := output.JobQueue(s.jobQueueAll)
	d.Infra.JobQueue = jobQueue
	workerActivity := workeractivitysvc.NewService(workerCtx, jobQueue)
	d.Infra.WorkerActivity = workerActivity
	pool := pkgworkers.NewPool(jobQueue, pkgworkers.PoolConfig{
		ExecutionTotalCount:           cfg.Jobs.Execution.TotalCount,
		ExecutionPerOrganizationCount: cfg.Jobs.Execution.PerOrganizationCount,
	}, logger, workerActivity)

	if s.emailSender != nil {
		sendEmailUC := sendemail.NewUseCase(s.emailSender)
		pool.Register(emailsender.New(sendEmailUC), 1)
	}

	// ── LLM registry (all providers with API keys; model id per job) ──
	llmReg := d.Infra.LLMRegistry
	if llmReg == nil {
		llmReg = llmregistry.NewFromEnv()
		d.Infra.LLMRegistry = llmReg
	}

	// ── Backlog generation (public endpoint, uses configured LLM provider) ──
	backlogProvider := env.GetString("NAOKI_LLM_PROVIDER").Default("deepseek")
	d.UseCases.GenerateBacklog = generatebacklog.NewUseCase(llmReg.Client(backlogProvider))

	// ── Enqueue eval (needed by repoinitprocess and ticket move) ────────
	var evalEnqueuer *ticketmove.EvalEnqueuer
	if cfg.Jobs.Enabled {
		evalEnqueuer = ticketmove.NewEvalEnqueuer(
			r.Ticket, r.TicketAgent, r.TicketTracker, r.VCSRepoLink, d.Services.JobDispatch,
		)
	}

	// ── NAOKIFILE_EVALUATION worker ─────────────────────────────
	if vcsReg != nil && d.Infra.EnvironmentsProvider != nil {
		blobReader := ghblobreader.NewReader(vcsReg)
		resolveUC := resolverepofile.NewService(r.VCSRepository, blobReader, r.Naokifile)
		buildImageUC := buildimage.NewUseCase(s.imgBuilder, logger)
		evaluateRepoUC := evaluaterepouc.NewUseCase(resolveUC, s.parser, buildImageUC, logger)

		var imageSmoker output.ImageSmoker
		if !env.GetBool("NAOKI_SMOKE_DISABLED").Default(false) {
			netMode := output.NetworkMode(strings.ToLower(strings.TrimSpace(env.GetString("NAOKI_SMOKE_NETWORK_MODE").Default(""))))
			if netMode == "" {
				netMode = output.NetworkBridge
			}
			imageSmoker = imagesmokerruntime.New(d.Infra.EnvironmentsProvider, os.TempDir(), netMode)
		}
		var smokeOrch finalizerepoeval.SmokeRunner
		if imageSmoker != nil {
			if r.ProjectSecretVault == nil {
				fmt.Fprintln(os.Stderr,
					"WARNING: smoke orchestrator wired without a project secret vault "+
						"(NAOKI_PROJECT_SECRETS_KEY unset) — NAOKIFILEs that declare "+
						"WORKFLOWS.RUNTIME.SECRETS will be recorded as awaiting_configuration "+
						"and skipped; declarations without secrets smoke normally.")
			}
			resolveRuntimeUC := declaredreqs.NewService(r.Project, r.VCSRepoLink, r.Naokifile, s.parser, r.ProjectEnv, r.ProjectSecretVault)
			smokeImageUC := smokerepoimage.NewUseCase(imageSmoker, r.RepoImageBuild, nil)
			smokeOrch = smokeorch.New(
				r.VCSRepository, r.VCSRepoLink, vcsReg,
				r.ProjectEnv, resolveRuntimeUC,
				r.RepoImageBuild, smokeImageUC, logger, nil,
			)
			if cfg.Environments.ProviderMode == "docker" && cfg.Environments.OCI.Registry == "" && !usingLocalRegistry(cfg.Environments.OCI.ImageBuildImpl) {
				fmt.Fprintln(os.Stderr,
					"WARNING: docker smoke is wired but NAOKI_OCI_REGISTRY is unset — builds still use "+
						"the ECS stub (digest without registry); image pulls will fail until "+
						"a real publisher backs ImageRef.")
			}
		}
		finalizeUC := finalizerepoeval.NewUseCase(r.RepoImageBuild, smokeOrch)
		persistUC := persistvirtual.New(r.Naokifile)
		commitUC := commitvolatile.NewUseCase(s.parser, persistUC, evaluateRepoUC, finalizeUC)
		naokiModel := cfg.Jobs.ModelFor(job.KindNaokifileEvaluation)
		naokiEvalLoop := agentloophatsu.New(agentloophatsu.Config{
			Model: naokiModel,
		}, logger)
		naokiAgentUC := naokifileagentuc.NewUseCase(
			d.Infra.EnvironmentsProvider,
			r.VCSRepository,
			vcsReg,
			r.Naokifile,
			naokiEvalLoop,
			llmReg.ClientForModel(naokiModel),
			s.parser,
			d.Infra.WebSearch,
			d.Infra.WebFetch,
			commitUC,
			naokifileagentuc.Config{MaxSetFailures: naokifileagentuc.DefaultMaxSetFailures},
		)
		evalProc := naokifileeval.NewUseCase(
			evaluateRepoUC, finalizeUC, naokiAgentUC, logger,
		)
		evalHandler := naokifileevalworker.New(evalProc)
		bootUC := wsbootstrap.NewUseCase(d.Infra.EnvironmentsProvider)
		shellUC := wsshellsteps.NewUseCase()
		repoInitProc := repoinitprocess.NewUseCase(
			r.Template, r.VCSInstallation, vcsReg,
			s.parser, buildImageUC,
			bootUC, shellUC,
			r.VCSRepository, r.VCSRepoLink, s.txMgr,
			d.Services.JobDispatch,
			logger,
			evalEnqueuer, r.Ticket, r.TicketTracker,
		)
		pool.Register(repoinitworker.New(repoInitProc, d.Services.Broadcast), 1)
		pool.Register(evalHandler, 5)
	}

	// ── Outbound notifier (composite + scope planners) ──
	{
		channels := []notifiersvc.Channel{
			{Label: "ticket", Impl: outboundticket.New(r.Ticket)},
		}
		if s.emailSender != nil {
			channels = append(channels, notifiersvc.Channel{
				Label: "email",
				Impl:  outboundemail.New(s.emailSender, cfg.SMTP.OutboundNotifyFrom),
			})
		}

		ticketAudience := ticketnotifier.NewAudienceResolver(
			r.Ticket, r.TicketTracker, r.ProjectMember,
			d.Infra.PermissionEnforcer, r.Account,
			ticketnotifier.AudienceConfig{FallbackEmail: cfg.SMTP.OutboundNotifyTo},
		)

		notifierSvc := notifiersvc.NewService(channels,
			map[outbound.ScopeKind]notifiersvc.AudienceResolver{
				outbound.ScopeTicket: ticketAudience,
			},
			map[outbound.ScopeKind]notifiersvc.AuditRecorder{
				outbound.ScopeTicket: ticketnotifier.NewAuditRecorder(d.Services.TicketEventAppend),
			},
		)
		d.Services.Notifier = notifierSvc

		planners := map[outbound.ScopeKind]output.OutboundScopePlanner{
			outbound.ScopeTicket: ticketnotifier.NewPlanner(r.Ticket, cfg.Application.BaseURL),
		}
		pool.Register(outboundcheckworker.New(outboundcheck.NewUseCase(notifierSvc, planners)), 1)
	}

	// ── Ticket move service (workers + UpdateTicket) ──
	var reaperW *evaluationworker.Reaper
	d.Services.TicketMove = ticketmove.NewTicketMoveService(
		r.TicketTracker, r.Ticket, s.txMgr, evalEnqueuer,
		r.OrgSubStatus, d.Services.JobDispatch, d.Services.Broadcast,
	)
	d.Services.DependencyAnalyzer = dependencyanalyzer.New(dependencyanalyzer.Deps{
		Tickets:       r.Ticket,
		Trackers:      r.TicketTracker,
		Links:         r.VCSRepoLink,
		Installations: r.VCSInstallation,
		VCS:           vcsReg,
		Events:        r.TicketEvent,
		TicketMove:    d.Services.TicketMove,
		EventAppend:   d.Services.TicketEventAppend,
		Logger:        logger,
	})
	d.Services.TicketMove = ticketmove.WithInProgressGuard(d.Services.TicketMove, d.Services.DependencyAnalyzer)
	d.UseCases.UpdateTicket = updateticket.NewUseCase(
		r.TicketTracker, r.Ticket, r.TicketAgent, r.OrgAgent, d.Services.TicketMove, s.txMgr,
	)

	// ── EVALUATION / DECOMPOSITION / EXECUTION / CODE_REVIEW ────
	if cfg.Jobs.Enabled {
		reasons := missingJobPrereqs(d.Infra.EnvironmentsProvider, vcsReg)
		if len(reasons) > 0 {
			fmt.Fprintf(os.Stderr, "evaluation worker disabled: %s\n", strings.Join(reasons, "; "))
		} else {
			imageReadiness := jobreadiness.New(r.Ticket, r.TicketTracker, r.VCSRepoLink, r.RepoImageBuild)

			evalModel := cfg.Jobs.ModelFor(job.KindEvaluation)
			evalLoop := agentloophatsu.New(agentloophatsu.Config{
				Model: evalModel,
			}, logger)
			evalUC := processevaluation.NewUseCase(
				d.Infra.EnvironmentsProvider, vcsReg, evalLoop, d.Services.Broadcast, workerActivity, llmReg.ClientForModel(evalModel),
				d.Infra.WebSearch, d.Infra.WebFetch,
				r.Ticket, r.TicketTracker, r.TicketEvent, r.Project, r.VCSRepoLink, r.VCSInstallation,
				d.Services.TicketMove, d.Services.DependencyAnalyzer, d.Services.PromptResolver, nil,
			).WithLogger(logger)
			applyUC := applyevaluation.NewUseCase(
				r.Ticket, r.TicketTracker, d.Services.TicketEventAppend, d.Services.JobDispatch, d.Services.Broadcast,
				d.Services.TicketMove, applyevaluation.Config{},
			)
			pool.Register(
				broadcastdecorators.WithTicketJobBroadcast(
					evaluationworker.New(evalUC, applyUC, imageReadiness).WithLogger(logger),
					d.Services.Broadcast,
				),
				cfg.Jobs.Eval.Workers,
			)
			reaperW = evaluationworker.NewReaper(d.Infra.EnvironmentsProvider, jobQueue, evaluationworker.ReaperConfig{
				ReapAge: cfg.Jobs.ReaperStaleAge,
			}, nil)

			// DECOMPOSITION
			decompModel := cfg.Jobs.ModelFor(job.KindDecomposition)
			decompProcUC := processdecomposition.NewUseCase(
				llmReg.ClientForModel(decompModel), d.Services.Broadcast, r.Ticket, r.TicketTracker, r.VCSRepoLink, r.TicketEvent,
				d.Services.PromptResolver,
				processdecomposition.Config{Model: decompModel},
			)
			decompApplyUC := applydecomposition.NewUseCase(
				r.Ticket, r.TicketTracker, r.TicketAgent, d.Services.TicketEventAppend, d.Services.JobDispatch, d.Services.Broadcast,
				d.Services.TicketMove, applydecomposition.Config{},
			)
			pool.Register(
				broadcastdecorators.WithTicketJobBroadcast(
					decompositionworker.New(decompProcUC, decompApplyUC),
					d.Services.Broadcast,
				),
				cfg.Jobs.Decomposition.Workers,
			)

			// EXECUTION
			blobReader := ghblobreader.NewReader(vcsReg)
			resolveNFUC := resolverepofile.NewService(r.VCSRepository, blobReader, r.Naokifile)
			resolveRTUC := declaredreqs.NewService(r.Project, r.VCSRepoLink, r.Naokifile, s.parser, r.ProjectEnv, r.ProjectSecretVault)

			execModel := cfg.Jobs.ModelFor(job.KindExecution)
			loop := agentloophatsu.New(agentloophatsu.Config{
				Model:                    execModel,
				MaxTokens:                cfg.Jobs.Execution.MaxTokens,
				MaxIterations:            cfg.Jobs.Execution.MaxIterations,
				MaxWallClock:             cfg.Jobs.Execution.MaxWallClock,
				ReusablePrefix:           true,
				CompactionThresholdBytes: 200_000,
				KeepRecentToolResults:    8,
			}, logger)

			procExecUC := processexecution.NewUseCase(
				d.Infra.EnvironmentsProvider, vcsReg, r.Ticket, r.TicketTracker, r.VCSRepoLink, r.VCSInstallation,
				r.RepoImageBuild, r.TicketEvent, r.Project, resolveNFUC, s.parser, resolveRTUC, r.ProjectEnv, loop, d.Services.Broadcast, workerActivity, llmReg.ClientForModel(execModel),
				d.Infra.WebSearch, d.Infra.WebFetch,
				wsshellsteps.NewUseCase(),
				d.Services.TicketMove,
				d.Services.PromptResolver,
				d.Services.DependencyAnalyzer,
			).WithLogger(logger)
			applyExecUC := applyexecution.NewUseCase(
				r.Ticket, r.TicketTracker, r.TicketEvent, d.Services.TicketEventAppend, d.Services.Broadcast, d.Services.TicketMove,
			)
			publishExecUC := publishexecution.NewUseCase(
				r.Ticket, r.TicketTracker, vcsReg, d.Services.JobDispatch, d.Services.Broadcast, d.Services.TicketMove,
				d.Services.DependencyAnalyzer,
			)
			if cfg.Jobs.Execution.TotalCount > 0 {
				pool.Register(
					broadcastdecorators.WithTicketJobBroadcast(
						executionworker.New(procExecUC, applyExecUC, publishExecUC, imageReadiness).WithLogger(logger),
						d.Services.Broadcast,
					),
					cfg.Jobs.Execution.TotalCount,
				)
			}

			// CODE_REVIEW
			if vcsReg != nil {
				crModel := cfg.Jobs.ModelFor(job.KindCodeReview)
				crLoop := agentloophatsu.New(agentloophatsu.Config{
					Model: crModel,
				}, logger)
				procCRUC := processcodereview.NewUseCase(
					vcsReg, r.Ticket, r.TicketTracker, crLoop, d.Services.Broadcast, workerActivity, llmReg.ClientForModel(crModel),
					d.Infra.WebSearch, d.Infra.WebFetch, d.Services.TicketMove,
					processcodereview.Config{Threshold: cfg.Jobs.CodeReview.Threshold},
				)
				applyCRUC := applycodereview.NewUseCase(
					r.Ticket, r.TicketTracker, d.Services.TicketEventAppend, d.Services.Broadcast, d.Services.TicketMove,
				)
				publishCRUC := publishcodereview.NewUseCase(r.Ticket, vcsReg, d.Services.Broadcast, cfg.Jobs.CodeReview.AutoMerge)
				finalizeCRUC := finalizecodereview.NewUseCase(r.Ticket, r.TicketTracker, d.Services.TicketMove, cfg.Jobs.CodeReview.AutoMerge).WithLogger(logger)
				pool.Register(
					broadcastdecorators.WithTicketJobBroadcast(
						codereviewworker.New(procCRUC, applyCRUC, publishCRUC, finalizeCRUC).WithLogger(logger),
						d.Services.Broadcast,
					),
					cfg.Jobs.CodeReview.Workers,
				)
			}
		}
	}

	// ── Create project from backlog ──────────────────────────────
	d.UseCases.CreateProjectFromBacklog = createbacklog.NewUseCase(
		d.UseCases.CreateProject,
		d.UseCases.CreateTicket,
		d.UseCases.CreateAgent,
		d.UseCases.CreateSkill,
		d.UseCases.LinkAgentSkill,
		r.TicketTracker,
		r.Template,
		d.UseCases.InitializeVCSRepository,
	)

	// ── Assistant chat send ──────────────────────────────────────
	// Wired here (not in WireInfra) because its write tools depend on
	// UpdateTicket and InitializeVCSRepository, which are built above.
	if cfg.Chat.Enabled {
		writeDeps := assistantwrites.Deps{
			CreateTicket:    d.UseCases.CreateTicket,
			UpdateTicket:    d.UseCases.UpdateTicket,
			DeleteTicket:    d.UseCases.DeleteTicket,
			TicketMove:      d.Services.TicketMove,
			Trackers:        r.TicketTracker,
			CreateProject:   d.UseCases.CreateProject,
			UpdateProject:   d.UseCases.UpdateProject,
			DeleteProject:   d.UseCases.DeleteProject,
			ListProjects:    d.UseCases.ListProjects,
			Templates:       r.Template,
			CreateAgent:     d.UseCases.CreateAgent,
			UpdateAgent:     d.UseCases.UpdateAgent,
			DeleteAgent:     d.UseCases.DeleteAgent,
			ListAgents:      d.UseCases.ListAgents,
			LinkSkill:       d.UseCases.LinkAgentSkill,
			UnlinkSkill:     d.UseCases.UnlinkAgentSkill,
			CreateDirective: d.UseCases.CreateDirective,
			UpdateDirective: d.UseCases.UpdateDirective,
			DeleteDirective: d.UseCases.DeleteDirective,
			ListDirectives:  d.UseCases.ListOrgDirectives,
			Log:             logger,
		}
		// Avoid a typed-nil interface: only set InitializeRepo when the hosted
		// VCS use case was actually built (it is nil when VCS is unconfigured).
		if d.UseCases.InitializeVCSRepository != nil {
			writeDeps.InitializeRepo = d.UseCases.InitializeVCSRepository
		}
		// GitHub connection tools require the user-OAuth use cases. They are nil
		// unless GitHub user OAuth is configured; set them only when built so the
		// tools report "not configured" instead of panicking on a typed nil.
		if d.UseCases.StartVCSOAuth != nil {
			writeDeps.StartGitHubOAuth = d.UseCases.StartVCSOAuth
		}
		if d.UseCases.ListVCSInstallations != nil {
			writeDeps.ListGitHubInstallations = d.UseCases.ListVCSInstallations
		}
		if d.UseCases.ListVCSInstallationRepos != nil {
			writeDeps.ListGitHubRepos = d.UseCases.ListVCSInstallationRepos
		}
		if d.UseCases.LinkVCSRepository != nil {
			writeDeps.LinkGitHubRepo = d.UseCases.LinkVCSRepository
		}
		writes := assistantwrites.NewService(writeDeps)
		plan := assistantplan.NewService(
			d.UseCases.GenerateBacklog,
			d.UseCases.CreateProjectFromBacklog,
			logger,
		)
		d.UseCases.SendChatMessage = sendchatmessage.NewUseCase(
			r.Chat,
			agentloophatsu.New(agentloophatsu.Config{
				MaxIterations: cfg.Chat.MaxIterations,
				MaxWallClock:  time.Duration(cfg.Chat.MaxMinutesTimeout) * time.Minute,
			}, logger),
			llmReg.StrictRoutingClient(),
			assistantreads.NewService(
				r.Ticket,
				r.TicketTracker,
				r.Project,
				r.TicketEvent,
				logger,
			),
			writes,
			plan,
			d.Infra.WebSearch,
			sendchatmessage.Options{
				DefaultModel:     cfg.Chat.DefaultModel,
				LeaseTimeout:     time.Duration(cfg.Chat.MaxMinutesLease) * time.Minute,
				MaxMessages:      cfg.Chat.MaxHistoryMessages,
				MaxHistoryTokens: cfg.Chat.MaxHistoryTokens,
			},
		)
	}

	// ── Final worker state ──────────────────────────────────────
	d.Infra.WorkerPool = pool
	d.Infra.Reaper = reaperW
}
