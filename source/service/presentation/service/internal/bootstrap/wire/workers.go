package wire

import (
	"fmt"
	"os"
	"strings"

	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
	"naokiagents/service/presentation/service/internal/bootstrap/env"

	imagesmokerruntime "naokiagents/service/adapters/imagesmoker/runtime"
	anthropicllm "naokiagents/service/adapters/llmclient/anthropic"
	deepseekllm "naokiagents/service/adapters/llmclient/deepseek"
	geminillm "naokiagents/service/adapters/llmclient/gemini"
	llmmock "naokiagents/service/adapters/llmclient/mock"
	openaillm "naokiagents/service/adapters/llmclient/openai"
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
	naokifileevalprocess "naokiagents/service/core/application/usecases/workspace/naokifileevaluation/process"
	smokeorch "naokiagents/service/adapters/workers/naokifileevaluation/smokeorch"
	outboundcheckworker "naokiagents/service/adapters/workers/outboundcheck"
	outboundcheck "naokiagents/service/core/application/usecases/outbound/check"
	repoinitworker "naokiagents/service/adapters/workers/repositoryinitialization"
	agentloophatsu "naokiagents/service/core/application/services/agentloop/engines/hatsu"
	notifiersvc "naokiagents/service/core/application/services/notifier"
	jobreadiness "naokiagents/service/core/application/services/jobreadiness"
	ticketnotifier "naokiagents/service/core/application/services/notifier/ticket"
	declaredreqs "naokiagents/service/core/application/services/projects"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	resolverepofile "naokiagents/service/core/application/services/workspace"
	"naokiagents/service/core/application/usecases/orchestrator/enqueue"
	listbyticket "naokiagents/service/core/application/usecases/orchestrator/listbyticket"
	applycodereview "naokiagents/service/core/application/usecases/tickets/codereview/apply"
	processcodereview "naokiagents/service/core/application/usecases/tickets/codereview/process"
	publishcodereview "naokiagents/service/core/application/usecases/tickets/codereview/publish"
	sendinvite "naokiagents/service/core/application/usecases/organizations/members/sendinvite"
	applydecomposition "naokiagents/service/core/application/usecases/tickets/decomposition/apply"
	processdecomposition "naokiagents/service/core/application/usecases/tickets/decomposition/process"
	applyevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/apply"
	processevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/process"
	publishevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/publish"
	applyexecution "naokiagents/service/core/application/usecases/tickets/execution/apply"
	processexecution "naokiagents/service/core/application/usecases/tickets/execution/process"
	publishexecution "naokiagents/service/core/application/usecases/tickets/execution/publish"
	updateticket "naokiagents/service/core/application/usecases/tickets/update"
	wsbootstrap "naokiagents/service/core/application/usecases/workspace/bootstrap"
	buildimage "naokiagents/service/core/application/usecases/workspace/build_image"
	commitvolatile "naokiagents/service/core/application/usecases/workspace/commit_volatile_naokifile"
	evaluaterepouc "naokiagents/service/core/application/usecases/workspace/evaluate_repo"
	finalizerepoeval "naokiagents/service/core/application/usecases/workspace/finalize_repo_eval"
	naokifileagentuc "naokiagents/service/core/application/usecases/workspace/naokifileagent"
	persistvirtual "naokiagents/service/core/application/usecases/workspace/persist_virtual_draft"
	wsshellsteps "naokiagents/service/core/application/usecases/workspace/posix_shell_steps"
	smokerepoimage "naokiagents/service/core/application/usecases/workspace/smoke_image"
	broadcastdecorators "naokiagents/service/core/application/library/broadcast/decorators"
	"naokiagents/service/core/domain/outbound"
	"naokiagents/service/core/ports/output"
)

func WireWorkers(cfg config.Config, d *dependencies.Dependencies, s *state) {
	r := d.Repos
	vcsReg := d.Infra.VCSRegistry
	logger := s.logger

	// ── Worker pool ─────────────────────────────────────────────
	jobQueue := output.JobQueue(s.jobQueueAll)
	d.Infra.JobQueue = jobQueue
	d.UseCases.ListJobsByTicket = listbyticket.NewUseCase(s.jobQueueAll)
	pool := pkgworkers.NewPool(jobQueue, pkgworkers.PoolConfig{}, logger)

	if s.emailSender != nil {
		sendInviteUC := sendinvite.NewUseCase(s.emailSender)
		pool.Register(emailsender.New(sendInviteUC), 1)
	}

	// ── LLM client ──────────────────────────────────────────────
	// Select provider via NAOKI_LLM_PROVIDER (deepseek|openai|anthropic|gemini).
	// Falls back to mock when the provider's API key is absent or init fails.
	var llm output.LLMClient
	switch strings.ToLower(os.Getenv("NAOKI_LLM_PROVIDER")) {
	case "openai":
		if cfg, ok := openaillm.ConfigFromEnv(); ok {
			c, err := openaillm.New(cfg)
			if err != nil {
				fmt.Fprintf(os.Stderr, "openai init failed, falling back to mock: %v\n", err)
			} else {
				llm = c
			}
		} else {
			fmt.Fprintln(os.Stderr, "NAOKI_OPENAI_API_KEY unset — using mock LLM")
		}
	case "anthropic":
		if cfg, ok := anthropicllm.ConfigFromEnv(); ok {
			c, err := anthropicllm.New(cfg)
			if err != nil {
				fmt.Fprintf(os.Stderr, "anthropic init failed, falling back to mock: %v\n", err)
			} else {
				llm = c
			}
		} else {
			fmt.Fprintln(os.Stderr, "NAOKI_ANTHROPIC_API_KEY unset — using mock LLM")
		}
	case "gemini":
		if cfg, ok := geminillm.ConfigFromEnv(); ok {
			c, err := geminillm.New(cfg)
			if err != nil {
				fmt.Fprintf(os.Stderr, "gemini init failed, falling back to mock: %v\n", err)
			} else {
				llm = c
			}
		} else {
			fmt.Fprintln(os.Stderr, "NAOKI_GEMINI_API_KEY unset — using mock LLM")
		}
	default: // deepseek (default behaviour)
		if cfg, ok := deepseekllm.ConfigFromEnv(); ok {
			c, err := deepseekllm.New(cfg)
			if err != nil {
				fmt.Fprintf(os.Stderr, "deepseek init failed, falling back to mock: %v\n", err)
			} else {
				llm = c
			}
		} else {
			fmt.Fprintln(os.Stderr, "NAOKI_DEEPSEEK_API_KEY unset — using mock LLM")
		}
	}
	if llm == nil {
		llm = llmmock.New()
	}
	d.Infra.LLM = llm

	// ── NAOKIFILE_EVALUATION worker ─────────────────────────────
	if vcsReg != nil && d.Infra.EnvironmentsProvider != nil && llm != nil {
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
		naokiEvalLoop := agentloophatsu.New(agentloophatsu.Config{
			Model: cfg.Jobs.Eval.Model,
		}, logger)
		naokiAgentUC := naokifileagentuc.NewUseCase(
			d.Infra.EnvironmentsProvider,
			r.VCSRepository,
			vcsReg,
			r.Naokifile,
			naokiEvalLoop,
			llm,
			s.parser,
			d.Infra.WebSearch,
			d.Infra.WebFetch,
			commitUC,
			naokifileagentuc.Config{MaxSetFailures: naokifileagentuc.DefaultMaxSetFailures},
		)
		evalProc := naokifileevalprocess.NewUseCase(
			evaluateRepoUC, finalizeUC, naokiAgentUC, logger,
		)
		evalHandler := naokifileevalworker.New(evalProc)
		bootUC := wsbootstrap.NewUseCase(d.Infra.EnvironmentsProvider)
		shellUC := wsshellsteps.NewUseCase()
		repoInitH := repoinitworker.New(
			r.Template, r.VCSInstallation, vcsReg,
			s.parser, buildImageUC,
			bootUC, shellUC,
			r.VCSRepository, r.VCSRepoLink, s.txMgr,
			s.enqueueNaokifileEval,
			d.Services.Broadcast,
			repoinitworker.Config{},
			logger,
		)
		pool.Register(repoInitH, 1)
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
				outbound.ScopeTicket: ticketnotifier.NewAuditRecorder(r.TicketEvent),
			},
		)
		d.Services.Notifier = notifierSvc

		planners := map[outbound.ScopeKind]output.OutboundScopePlanner{
			outbound.ScopeTicket: ticketnotifier.NewPlanner(r.Ticket, cfg.Application.BaseURL),
		}
		pool.Register(outboundcheckworker.New(outboundcheck.NewUseCase(notifierSvc, planners)), 1)
	}

	// ── Ticket move service (workers + UpdateTicket) ──
	var (
		enqueueEvalUC *enqueue.UseCase
		reaperW       *evaluationworker.Reaper
	)
	if cfg.Jobs.Enabled {
		enqueueEvalUC = enqueue.NewUseCase(r.Ticket, r.TicketTracker, r.VCSRepoLink, jobQueue, enqueue.Config{})
	}
	d.Services.TicketMove = ticketmove.NewTicketMoveService(
		r.TicketTracker, r.Ticket, s.txMgr, enqueueEvalUC,
		r.OrgSubStatus, jobQueue, d.Services.Broadcast,
	)
	d.UseCases.UpdateTicket = updateticket.NewUseCase(r.TicketTracker, r.Ticket, d.Services.TicketMove)

	// ── EVALUATION / DECOMPOSITION / EXECUTION / CODE_REVIEW ────
	if cfg.Jobs.Enabled {
		reasons := missingJobPrereqs(d.Infra.EnvironmentsProvider, vcsReg)
		if len(reasons) > 0 {
			fmt.Fprintf(os.Stderr, "evaluation worker disabled: %s\n", strings.Join(reasons, "; "))
		} else {
			imageReadiness := jobreadiness.New(r.Ticket, r.TicketTracker, r.VCSRepoLink, r.RepoImageBuild)

			evalLoop := agentloophatsu.New(agentloophatsu.Config{
				Model: cfg.Jobs.Eval.Model,
			}, logger)
			evalUC := processevaluation.NewUseCase(
				d.Infra.EnvironmentsProvider, vcsReg, evalLoop, d.Services.Broadcast, llm,
				d.Infra.WebSearch, d.Infra.WebFetch,
				r.Ticket, r.TicketTracker, r.VCSRepoLink, r.VCSInstallation,
				d.Services.TicketMove, nil,
			)
			publishUC := publishevaluation.NewUseCase(r.Ticket, d.Services.Broadcast)
			applyUC := applyevaluation.NewUseCase(
				r.Ticket, r.TicketTracker, r.TicketEvent, jobQueue, d.Services.Broadcast,
				d.Services.TicketMove, applyevaluation.Config{},
			)
			pool.Register(
				broadcastdecorators.WithTicketJobBroadcast(
					evaluationworker.New(evalUC, applyUC, publishUC, imageReadiness).WithLogger(logger),
					d.Services.Broadcast,
				),
				cfg.Jobs.Eval.Workers,
			)
			reaperW = evaluationworker.NewReaper(d.Infra.EnvironmentsProvider, evaluationworker.ReaperConfig{}, nil)

			// DECOMPOSITION
			decompModel := cfg.Jobs.Decomposition.Model
			if decompModel == "" {
				decompModel = cfg.Jobs.Eval.Model
			}
			decompProcUC := processdecomposition.NewUseCase(llm, d.Services.Broadcast, r.Ticket, processdecomposition.Config{Model: decompModel})
			decompApplyUC := applydecomposition.NewUseCase(
				r.Ticket, r.TicketTracker, r.TicketEvent, jobQueue, d.Services.Broadcast,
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
			if llm != nil {
				blobReader := ghblobreader.NewReader(vcsReg)
				resolveNFUC := resolverepofile.NewService(r.VCSRepository, blobReader, r.Naokifile)
				resolveRTUC := declaredreqs.NewService(r.Project, r.VCSRepoLink, r.Naokifile, s.parser, r.ProjectEnv, r.ProjectSecretVault)

				execModel := cfg.Jobs.Eval.Model
				if v := strings.TrimSpace(env.GetString("NAOKI_EXECUTION_MODEL").Default("")); v != "" {
					execModel = v
				}
				loop := agentloophatsu.New(agentloophatsu.Config{
					Model: execModel, MaxTokens: cfg.Jobs.Execution.MaxTokens, MaxIterations: cfg.Jobs.Execution.MaxIterations,
				}, logger)

				procExecUC := processexecution.NewUseCase(
					d.Infra.EnvironmentsProvider, vcsReg, r.Ticket, r.TicketTracker, r.VCSRepoLink, r.VCSInstallation,
					r.RepoImageBuild, r.TicketEvent, resolveNFUC, s.parser, resolveRTUC, r.ProjectEnv, loop, d.Services.Broadcast, llm,
					d.Infra.WebSearch, d.Infra.WebFetch,
					wsshellsteps.NewUseCase(),
					d.Services.TicketMove,
				).WithLogger(logger)
				applyExecUC := applyexecution.NewUseCase(
					r.Ticket, r.TicketTracker, r.TicketEvent, d.Services.Broadcast, d.Services.TicketMove,
				)
				publishExecUC := publishexecution.NewUseCase(
					r.Ticket, r.TicketTracker, vcsReg, jobQueue, d.Services.Broadcast, d.Services.TicketMove,
				)
				pool.Register(
					broadcastdecorators.WithTicketJobBroadcast(
						executionworker.New(procExecUC, applyExecUC, publishExecUC, imageReadiness).WithLogger(logger),
						d.Services.Broadcast,
					),
					cfg.Jobs.Execution.Workers,
				)

				// CODE_REVIEW
				if llm != nil && vcsReg != nil {
					crModel := cfg.Jobs.CodeReview.Model
					if crModel == "" {
						crModel = cfg.Jobs.Eval.Model
					}
					crLoop := agentloophatsu.New(agentloophatsu.Config{
						Model: crModel,
					}, logger)
					procCRUC := processcodereview.NewUseCase(
						vcsReg, r.Ticket, r.TicketTracker, crLoop, d.Services.Broadcast, llm,
						d.Infra.WebSearch, d.Infra.WebFetch, d.Services.TicketMove,
						processcodereview.Config{Threshold: cfg.Jobs.CodeReview.Threshold},
					)
					applyCRUC := applycodereview.NewUseCase(
						r.Ticket, r.TicketTracker, r.TicketEvent, jobQueue, d.Services.Broadcast, d.Services.TicketMove,
					)
					publishCRUC := publishcodereview.NewUseCase(r.Ticket, vcsReg, d.Services.Broadcast, cfg.Jobs.CodeReview.AutoMerge)
					pool.Register(
						broadcastdecorators.WithTicketJobBroadcast(
							codereviewworker.New(procCRUC, applyCRUC, publishCRUC).WithLogger(logger),
							d.Services.Broadcast,
						),
						cfg.Jobs.CodeReview.Workers,
					)
				}
			}
		}
	}

	// ── Final worker state ──────────────────────────────────────
	d.Infra.WorkerPool = pool
	d.Infra.Reaper = reaperW
	d.UseCases.EnqueueEval = enqueueEvalUC
}
