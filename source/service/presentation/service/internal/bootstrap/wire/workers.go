package wire

import (
	"fmt"
	"os"
	"strings"

	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
	"naokiagents/service/presentation/service/internal/bootstrap/env"

	hatsuloop "naokiagents/service/adapters/agenticloop/hatsu"
	imagesmokerruntime "naokiagents/service/adapters/imagesmoker/runtime"
	deepseekagent "naokiagents/service/adapters/llmagent/deepseek"
	deepseekllm "naokiagents/service/adapters/llmclient/deepseek"
	llmmock "naokiagents/service/adapters/llmclient/mock"
	ghblobreader "naokiagents/service/adapters/naokifileblobreader/github"
	pkgworkers "naokiagents/service/adapters/workers"
	codereviewworker "naokiagents/service/adapters/workers/codereview"
	decompositionworker "naokiagents/service/adapters/workers/decomposition"
	emailsender "naokiagents/service/adapters/workers/emailsender"
	evaluationworker "naokiagents/service/adapters/workers/evaluation"
	executionworker "naokiagents/service/adapters/workers/execution"
	naokifileevalworker "naokiagents/service/adapters/workers/naokifileevaluation"
	smokeorch "naokiagents/service/adapters/workers/naokifileevaluation/smokeorch"
	repoinitworker "naokiagents/service/adapters/workers/repositoryinitialization"
	declaredreqs "naokiagents/service/core/application/services/projects"
	transitionticket "naokiagents/service/core/application/services/tickets"
	resolverepofile "naokiagents/service/core/application/services/workspace"
	"naokiagents/service/core/application/usecases/orchestrator/enqueue"
	listbyticket "naokiagents/service/core/application/usecases/orchestrator/listbyticket"
	applycodereview "naokiagents/service/core/application/usecases/tickets/codereview/apply"
	processcodereview "naokiagents/service/core/application/usecases/tickets/codereview/process"
	publishcodereview "naokiagents/service/core/application/usecases/tickets/codereview/publish"
	applydecomposition "naokiagents/service/core/application/usecases/tickets/decomposition/apply"
	processdecomposition "naokiagents/service/core/application/usecases/tickets/decomposition/process"
	applyevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/apply"
	processevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/process"
	publishevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/publish"
	applyexecution "naokiagents/service/core/application/usecases/tickets/execution/apply"
	processexecution "naokiagents/service/core/application/usecases/tickets/execution/process"
	publishexecution "naokiagents/service/core/application/usecases/tickets/execution/publish"
	wsbootstrap "naokiagents/service/core/application/usecases/workspace/bootstrap"
	buildimage "naokiagents/service/core/application/usecases/workspace/build_image"
	evaluaterepouc "naokiagents/service/core/application/usecases/workspace/evaluate_repo"
	wsshellsteps "naokiagents/service/core/application/usecases/workspace/posix_shell_steps"
	proposenaokifile "naokiagents/service/core/application/usecases/workspace/propose_naokifile"
	smokerepoimage "naokiagents/service/core/application/usecases/workspace/smoke_image"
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
		pool.Register(emailsender.New(s.emailSender), 1)
	}

	// ── LLM client ──────────────────────────────────────────────
	var llm output.LLMClient
	if dsCfg, ok := deepseekllm.ConfigFromEnv(); ok {
		ds, err := deepseekllm.New(dsCfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "deepseek init failed, falling back to mock: %v\n", err)
			llm = llmmock.New()
		} else {
			llm = ds
		}
	} else {
		fmt.Fprintln(os.Stderr, "NAOKI_DEEPSEEK_API_KEY unset — using mock LLM")
		llm = llmmock.New()
	}
	d.Infra.LLM = llm

	// ── NAOKIFILE_EVALUATION worker ─────────────────────────────
	if vcsReg != nil {
		blobReader := ghblobreader.NewReader(vcsReg)
		resolveUC := resolverepofile.NewService(r.VCSRepository, blobReader, r.Naokifile)
		buildImageUC := buildimage.NewUseCase(s.imgBuilder, logger)
		evaluateRepoUC := evaluaterepouc.NewUseCase(resolveUC, s.parser, buildImageUC, logger)
		proposeUC := proposenaokifile.NewUseCase(r.VCSRepository, vcsReg, llm, s.parser, cfg.Jobs.Eval.Model, logger)

		var imageSmoker output.ImageSmoker
		if d.Infra.ContainerRuntime != nil && !env.GetBool("NAOKI_SMOKE_DISABLED").Default(false) {
			netMode := output.NetworkMode(strings.ToLower(strings.TrimSpace(env.GetString("NAOKI_SMOKE_NETWORK_MODE").Default(""))))
			if netMode == "" {
				netMode = output.NetworkBridge
			}
			imageSmoker = imagesmokerruntime.New(d.Infra.ContainerRuntime, os.TempDir(), netMode)
		}
		var smokeOrch naokifileevalworker.SmokeOrchestrator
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
			if cfg.Runtime.ContainerMode == "docker" && cfg.Runtime.OCI.Registry == "" && !usingLocalRegistry(cfg.Runtime.OCI.ImageBuildImpl) {
				fmt.Fprintln(os.Stderr,
					"WARNING: docker smoke is wired but NAOKI_OCI_REGISTRY is unset — builds still use "+
						"the ECS stub (digest without registry); container pulls will fail until "+
						"a real publisher backs ImageRef.")
			}
		}
		var evalHandler *naokifileevalworker.Handler
		if smokeOrch != nil {
			evalHandler = naokifileevalworker.NewWithSmoke(
				evaluateRepoUC, proposeUC, s.parser,
				r.Naokifile, r.RepoImageBuild,
				smokeOrch, naokifileevalworker.Config{},
			)
		} else {
			evalHandler = naokifileevalworker.New(
				evaluateRepoUC, proposeUC, s.parser,
				r.Naokifile, r.RepoImageBuild,
				naokifileevalworker.Config{},
			)
		}
		evalHandler.WithLogger(logger)
		if d.Infra.ContainerRuntime != nil {
			var naokifileAgent output.LLMAgent
			if dsCfg, ok := deepseekagent.ConfigFromEnv(); ok {
				if ag, err := deepseekagent.New(dsCfg); err == nil {
					naokifileAgent = ag
				}
			}
			if naokifileAgent != nil {
				evalHandler.WithAgentLoop(
					d.Infra.ContainerRuntime, r.VCSRepository, vcsReg,
					r.Naokifile, naokifileAgent,
					cfg.Jobs.Eval.Model, "",
				)
			}
			bootUC := wsbootstrap.NewUseCase(d.Infra.ContainerRuntime)
			shellUC := wsshellsteps.NewUseCase(d.Infra.ContainerRuntime)
			repoInitH := repoinitworker.New(
				r.Template, r.VCSInstallation, vcsReg,
				s.parser, buildImageUC,
				bootUC, shellUC,
				d.Infra.ContainerRuntime,
				r.VCSRepository, r.VCSRepoLink, s.txMgr,
				s.enqueueNaokifileEval,
				repoinitworker.Config{},
				logger,
			)
			pool.Register(repoInitH, 1)
		}
		pool.Register(evalHandler, 5)
	}

	// ── EVALUATION / DECOMPOSITION / EXECUTION / CODE_REVIEW ────
	var (
		enqueueEvalUC *enqueue.UseCase
		reaperW       *evaluationworker.Reaper
	)
	if cfg.Jobs.Enabled {
		reasons := missingJobPrereqs(d.Infra.ContainerRuntime, vcsReg)
		if len(reasons) > 0 {
			fmt.Fprintf(os.Stderr, "evaluation worker disabled: %s\n", strings.Join(reasons, "; "))
		} else {
			enqueueEvalUC = enqueue.NewUseCase(r.Ticket, r.TicketTracker, r.VCSRepoLink, jobQueue, enqueue.Config{})
			evalUC := processevaluation.NewUseCase(
				d.Infra.ContainerRuntime, vcsReg, llm,
				r.Ticket, r.TicketTracker, r.VCSRepoLink, r.VCSInstallation,
				processevaluation.Config{EvalImage: cfg.Jobs.Eval.Image, EvalModel: cfg.Jobs.Eval.Model},
			)
			publishUC := publishevaluation.NewUseCase(r.Ticket)
			applyUC := applyevaluation.NewUseCase(r.Ticket, r.TicketEvent, jobQueue, applyevaluation.Config{})
			pool.Register(evaluationworker.New(evalUC, applyUC, publishUC, r.Ticket, r.TicketTracker, r.VCSRepoLink, r.RepoImageBuild).WithLogger(logger), cfg.Jobs.Eval.Workers)
			reaperW = evaluationworker.NewReaper(d.Infra.ContainerRuntime, evaluationworker.ReaperConfig{}, nil)

			// DECOMPOSITION
			decompModel := cfg.Jobs.Decomposition.Model
			if decompModel == "" {
				decompModel = cfg.Jobs.Eval.Model
			}
			decompProcUC := processdecomposition.NewUseCase(llm, r.Ticket, processdecomposition.Config{Model: decompModel})
			decompApplyUC := applydecomposition.NewUseCase(r.Ticket, r.TicketTracker, r.VCSRepoLink, r.TicketEvent, jobQueue, applydecomposition.Config{})
			pool.Register(decompositionworker.New(decompProcUC, decompApplyUC), cfg.Jobs.Decomposition.Workers)

			// EXECUTION
			var llmAgent output.LLMAgent
			if dsCfg, ok := deepseekagent.ConfigFromEnv(); ok {
				ag, err := deepseekagent.New(dsCfg)
				if err != nil {
					fmt.Fprintf(os.Stderr, "deepseek llm agent init failed, EXECUTION worker disabled: %v\n", err)
				} else {
					llmAgent = ag
				}
			} else {
				fmt.Fprintln(os.Stderr, "NAOKI_DEEPSEEK_API_KEY unset — EXECUTION worker disabled (LLMAgent required)")
			}
			if llmAgent != nil {
				blobReader := ghblobreader.NewReader(vcsReg)
				resolveNFUC := resolverepofile.NewService(r.VCSRepository, blobReader, r.Naokifile)
				resolveRTUC := declaredreqs.NewService(r.Project, r.VCSRepoLink, r.Naokifile, s.parser, r.ProjectEnv, r.ProjectSecretVault)

				execModel := cfg.Jobs.Eval.Model
				if v := strings.TrimSpace(env.GetString("NAOKI_EXECUTION_MODEL").Default("")); v != "" {
					execModel = v
				}
				loop := hatsuloop.New(llmAgent, hatsuloop.Config{
					Model: execModel, MaxTokens: cfg.Jobs.Execution.MaxTokens, MaxIterations: cfg.Jobs.Execution.MaxIterations,
				}, logger)

				imgRefHost, imgRefRepo := executionImageRefBase(
					cfg.Runtime.OCI.ImageBuildImpl, cfg.Runtime.OCI.Registry, cfg.Runtime.OCI.AdvertisedRegistry, cfg.Runtime.OCI.RepositoryPrefix,
				)
				procExecUC := processexecution.NewUseCase(
					d.Infra.ContainerRuntime, vcsReg, r.Ticket, r.TicketTracker, r.VCSRepoLink, r.VCSInstallation,
					r.RepoImageBuild, resolveNFUC, s.parser, resolveRTUC, r.ProjectEnv, loop,
					processexecution.Config{ImageRefHost: imgRefHost, ImageRefRepo: imgRefRepo},
				).WithLogger(logger)
				applyExecUC := applyexecution.NewUseCase(r.Ticket, r.TicketEvent)
				publishExecUC := publishexecution.NewUseCase(r.Ticket, vcsReg, jobQueue)
				pool.Register(executionworker.New(procExecUC, applyExecUC, publishExecUC).WithLogger(logger), cfg.Jobs.Execution.Workers)

				// CODE_REVIEW
				if llm != nil && vcsReg != nil {
					crModel := cfg.Jobs.CodeReview.Model
					if crModel == "" {
						crModel = cfg.Jobs.Eval.Model
					}
					procCRUC := processcodereview.NewUseCase(vcsReg, r.Ticket, llm,
						processcodereview.Config{Model: crModel, Threshold: cfg.Jobs.CodeReview.Threshold})
					applyCRUC := applycodereview.NewUseCase(r.Ticket, r.TicketEvent, jobQueue)
					publishCRUC := publishcodereview.NewUseCase(r.Ticket, vcsReg, cfg.Jobs.CodeReview.AutoMerge)
					pool.Register(codereviewworker.New(procCRUC, applyCRUC, publishCRUC).WithLogger(logger), cfg.Jobs.CodeReview.Workers)
				}
			}
		}
	}

	// ── Transition ticket service ───────────────────────────────
	d.Services.TicketTransition = transitionticket.NewService(r.TicketTracker, r.Ticket, s.txMgr, enqueueEvalUC)

	// ── Final worker state ──────────────────────────────────────
	d.Infra.WorkerPool = pool
	d.Infra.Reaper = reaperW
	d.UseCases.EnqueueEval = enqueueEvalUC
}
