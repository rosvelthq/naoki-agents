package wire

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	generatebacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/generate"
	"naokiagents/service/infrastructure/di"
	"naokiagents/service/presentation/service/internal/bootstrap/composition"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
	"naokiagents/service/presentation/service/internal/bootstrap/dependencies"
	"naokiagents/service/presentation/service/internal/bootstrap/env"
	"naokiagents/service/presentation/service/internal/bootstrap/llmregistry"

	jobmachinebridge "naokiagents/service/adapters/jobqueue/jobmachine"
	naokifileevalworker "naokiagents/service/adapters/workers/naokifileevaluation"

	environmenthandlers "naokiagents/service/adapters/httpapi/platform/handlers/environments"
	imagesmokerruntime "naokiagents/service/adapters/imagesmoker/runtime"
	pkgworkers "naokiagents/service/adapters/workers"
	billingseatsync "naokiagents/service/adapters/workers/billingseatsync"
	emailsender "naokiagents/service/adapters/workers/emailsender"
	environmentreaper "naokiagents/service/adapters/workers/environmentreaper"
	evaluationworker "naokiagents/service/adapters/workers/evaluation"
	supabasereconciler "naokiagents/service/adapters/workers/supabasereconciler"
	"naokiagents/service/core/application/interfaces"
	broadcastdecorators "naokiagents/service/core/application/library/broadcast/decorators"
	envshared "naokiagents/service/core/application/library/environments"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	workeractivitysvc "naokiagents/service/core/application/services/jobs/workeractivity"
	applyseatsync "naokiagents/service/core/application/usecases/billing/capabilities/seatsync/apply"
	destroyenvironment "naokiagents/service/core/application/usecases/orchestrator/resources/environments/destroy"
	sendemail "naokiagents/service/core/application/usecases/outbound/sendemail"
	createpinmsg "naokiagents/service/core/application/usecases/tickets/resources/commentpinmessages/create"
	createpin "naokiagents/service/core/application/usecases/tickets/resources/commentpins/create"
	updatepin "naokiagents/service/core/application/usecases/tickets/resources/commentpins/update"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/ecosystem"
)

func WireWorkers(cfg config.Config, d *dependencies.Dependencies, s *state, workerCtx context.Context) error {
	r := d.Repos
	vcsReg := d.Infra.VCSRegistry
	logger := s.logger

	jobQueue := output.JobQueue(s.jobQueueAll)
	d.Infra.JobQueue = jobQueue
	if jq, ok := s.jobQueueAll.(*jobmachinebridge.Queue); ok {
		staleNote := "stale RUNNING job reclaimed on worker startup"
		staleBefore := time.Now().Add(-2 * time.Minute)
		reclaimed, err := jq.ReclaimStaleRunning(context.Background(), staleBefore, staleNote)
		if err != nil {
			fmt.Fprintf(os.Stderr, "bootstrap: reclaim stale running jobs: %v\n", err)
		} else if len(reclaimed) > 0 {
			fmt.Fprintf(os.Stderr, "bootstrap: reclaimed %d stale RUNNING job(s)\n", len(reclaimed))
			for _, j := range reclaimed {
				naokifileevalworker.ReleaseInterrupted(context.Background(), r.Naokifile, nil, nil, j, staleNote)
			}
		}
	}
	workerActivity := workeractivitysvc.NewService(workerCtx, jobQueue, logger)
	d.Infra.WorkerActivity = workerActivity
	pool := pkgworkers.NewPool(jobQueue, pkgworkers.PoolConfig{
		ExecutionTotalCount:           cfg.Jobs.Execution.TotalCount,
		ExecutionPerOrganizationCount: cfg.Jobs.Execution.PerOrganizationCount,
	}, logger, workerActivity)

	if s.emailSender != nil {
		sendEmailUC := sendemail.NewUseCase(s.emailSender)
		pool.Register(emailsender.New(sendEmailUC), 1)
	}
	if cfg.Billing.Enabled && d.Services.Subscriptions != nil {
		pool.Register(billingseatsync.New(applyseatsync.NewUseCase(d.Services.Subscriptions)), 1)
	}

	llmReg := d.Infra.LLMRegistry
	if llmReg == nil {
		llmReg = llmregistry.NewFromEnv()
		d.Infra.LLMRegistry = llmReg
	}

	backlogProvider := env.GetString("INTERNAL:LLM:PROVIDER").Default("deepseek")
	// Expose the global backlog generator to the scoped graph so the chat
	// planning tools (assistantplan) can resolve it per request.
	composition.AddSingleton(d.App, func(r di.Resolver) (*generatebacklog.UseCase, error) {
		return generatebacklog.NewUseCase(
			llmReg.Client(backlogProvider),
			meteredCompleter(r, d.Infra.LLMPricing, logger),
		), nil
	})

	var imageSmoker output.ImageSmoker
	if vcsReg != nil && d.Infra.Ecosystem != nil && !env.GetBool("INTERNAL:SMOKE:DISABLED").Default(false) {
		netMode := ecosystem.NetMode(strings.ToLower(strings.TrimSpace(env.GetString("INTERNAL:SMOKE:NETWORK_MODE").Default(""))))
		if netMode == "" {
			netMode = ecosystem.NetBridge
		}
		imageSmoker = imagesmokerruntime.New(d.Infra.Ecosystem, os.TempDir(), netMode)
		if cfg.Secrets.ProjectKey == "" {
			fmt.Fprintln(os.Stderr,
				"WARNING: smoke orchestrator wired without INTERNAL__SECRETS__PROJECT__KEY — "+
					"jobs that need sensitive variables cannot decrypt and will be recorded as "+
					"awaiting_configuration and skipped; plaintext-only declarations smoke normally.")
		}
		if cfg.Environments.ProviderMode == "docker" && cfg.Environments.OCI.Registry == "" && !usingLocalRegistry(cfg.Environments.OCI.ImageBuildImpl) {
			fmt.Fprintln(os.Stderr,
				"WARNING: docker smoke is wired but INTERNAL__OCI__REGISTRY is unset — builds still use "+
					"the ECS stub (digest without registry); image pulls will fail until "+
					"a real publisher backs ImageRef.")
		}
	}

	composition.RegisterWorkerUseCases(d.App, composition.WorkerRegisterDeps{
		RegisterDeps: composition.RegisterDeps{
			PG:          nil, // unused in worker registration
			TxMgr:       s.txMgr,
			Logger:      logger,
			Broadcast:   d.Services.Broadcast,
			JobDispatch: d.Services.JobDispatch,
			Platform: composition.PlatformRepos{
				Account:         r.Account,
				Organization:    r.Organization,
				OrgRole:         r.OrgRole,
				ProjectRole:     r.ProjectRole,
				OrgSubStatus:    r.OrgSubStatus,
				Naokifile:       r.Naokifile,
				VCSInstallation: r.VCSInstallation,
				VCSRepository:   r.VCSRepository,
				RepoImageBuild:  r.RepoImageBuild,
				Template:        r.Template,
			},
			LLMRegistry:                llmReg,
			PricingCatalog:             d.Infra.LLMPricing,
			Parser:                     s.parser,
			ImageBuilder:               s.imgBuilder,
			JobsEnabled:                cfg.Jobs.Enabled,
			JobsAgentic:                cfg.Jobs.Agentic,
			ProjectSecretKey:           cfg.Secrets.ProjectKey,
			OrgKeys:                    d.Infra.OrgKeys,
			MCPProvider:                d.Infra.MCP,
			MCPEnabled:                 cfg.MCP.Enabled,
			SupabaseIntegrationService: d.Services.SupabaseIntegration,
			Ecosystem:                  d.Infra.Ecosystem,
			VCSRegistry:                vcsReg,
			WebSearch:                  d.Infra.WebSearch,
			WebFetch:                   d.Infra.WebFetch,
			SMTPOutboundFrom:           cfg.SMTP.OutboundNotifyFrom,
		},
		WorkerActivity:       workerActivity,
		ImageSmoker:          imageSmoker,
		Jobs:                 cfg.Jobs,
		ApplicationBaseURL:   cfg.Application.BaseURL,
		SMTPOutboundNotifyTo: cfg.SMTP.OutboundNotifyTo,
		EmailSender:          s.emailSender,
		SlackIntegration:     d.Repos.SlackIntegration,
		PodDriverMode:        cfg.Environments.ProviderMode,
		OCIRegistry:          cfg.Environments.OCI.Registry,
		ImageBuildImpl:       cfg.Environments.OCI.ImageBuildImpl,
	})

	d.App.Build()
	d.UseCases.GenerateBacklog = di.MustGet[*generatebacklog.UseCase](d.App.Container())

	// The proxy asks the Ecosystems service where a unit answers, so what has to
	// exist is that service and not the driver under it. They are built from the
	// same value, so which deployments get a proxy does not change.
	if d.Infra.Ecosystem != nil && d.Infra.EnvironmentProxy == nil {
		toolsOrigins, err := previewToolsOrigins()
		if err != nil {
			return fmt.Errorf("environment proxy: %w", err)
		}
		proxy, err := environmenthandlers.NewProxy(
			environmenthandlers.ProxyConfig{
				EnvironmentDomain:     cfg.Application.EnvironmentDomain,
				PublicBaseURL:         cfg.Application.BaseURL,
				SecureCookies:         cfg.Application.EnvironmentSecureCookies,
				AllowedSessionOrigins: envshared.SessionCORSOriginsFromBaseURL(cfg.Application.BaseURL, sessionCORSExtraOrigins()...),
				PreviewToolsOrigins:   toolsOrigins,
				Accounts:              d.Repos.Account,
				AvatarURLs: func(ctx context.Context, accountIDs []string) (map[string]string, error) {
					if d.Repos.AccountAvatar == nil || d.Services.ObjectStorage == nil {
						return map[string]string{}, nil
					}
					objectIDs, err := d.Repos.AccountAvatar.GetAccountAvatarObjectIDs(ctx, accountIDs)
					if err != nil {
						return nil, err
					}
					urls := make(map[string]string, len(objectIDs))
					for accountID, objectID := range objectIDs {
						url, err := d.Services.ObjectStorage.SignedURL(ctx, objectID)
						if err == nil && url != "" {
							urls[accountID] = url
						}
					}
					return urls, nil
				},
				PreviewPins: environmenthandlers.PreviewPinOperations{
					Repository: func(r *http.Request) (output.CommentPinRepository, error) {
						scope, err := environmenthandlers.RequestScope(r)
						if err != nil {
							return nil, err
						}
						return di.Get[output.CommentPinRepository](scope)
					},
					Create: func(r *http.Request, cmd createpin.Command) (createpin.Response, error) {
						scope, err := environmenthandlers.RequestScope(r)
						if err != nil {
							return createpin.Response{}, err
						}
						uc, err := di.Get[*createpin.UseCase](scope)
						if err != nil {
							return createpin.Response{}, err
						}
						return uc.Execute(r.Context(), cmd)
					},
					CreateMessage: func(r *http.Request, cmd createpinmsg.Command) (createpinmsg.Response, error) {
						scope, err := environmenthandlers.RequestScope(r)
						if err != nil {
							return createpinmsg.Response{}, err
						}
						uc, err := di.Get[*createpinmsg.UseCase](scope)
						if err != nil {
							return createpinmsg.Response{}, err
						}
						return uc.Execute(r.Context(), cmd)
					},
					Update: func(r *http.Request, cmd updatepin.Command) (updatepin.Response, error) {
						scope, err := environmenthandlers.RequestScope(r)
						if err != nil {
							return updatepin.Response{}, err
						}
						uc, err := di.Get[*updatepin.UseCase](scope)
						if err != nil {
							return updatepin.Response{}, err
						}
						return uc.Execute(r.Context(), cmd)
					},
					CanInProject: func(r *http.Request, accountID, projectID, resource, action string) error {
						scope, err := environmenthandlers.RequestScope(r)
						if err != nil {
							return err
						}
						enforcer, err := di.Get[output.PermissionEnforcer](scope)
						if err != nil {
							return err
						}
						return enforcer.CanInProject(r.Context(), accountID, projectID, resource, action)
					},
				},
			},
			d.App.Container(),
			d.Infra.EnvironmentRoutingReader,
			d.Infra.Ecosystem,
			d.Infra.AuthProvider,
			cfg.Secrets.EnvironmentSessionSecret,
		)
		if err != nil {
			return fmt.Errorf("environment proxy: %w", err)
		}
		d.Infra.EnvironmentProxy = proxy.WithTerminalAuditLogger(d.Infra.Logger)
	}

	pool.Register(&scopedOutboundCheckWorker{app: d.App}, 1)
	pool.Register(&scopedTicketActionRunWorker{app: d.App}, 1)
	if d.Services.SupabaseIntegration != nil {
		pool.Register(&scopedSupabaseBranchWorker{app: d.App}, 2)
		d.Infra.SupabaseReconciler = supabasereconciler.New(func(ctx context.Context) ([]supabasereconciler.Candidate, error) {
			rows, err := s.pg.Conn(ctx).QueryContext(ctx, `SELECT a.organization_id,a.id
				FROM wsp_supabase_ticket_assignments a
				JOIN wsp_integration_resources r ON r.organization_id=a.organization_id AND r.id=a.integration_resource_id
				WHERE a.provisioning_requested_at IS NOT NULL AND r.enabled
				  AND (a.status IN ('pending','failed')
				   OR (a.status='provisioning' AND a.updated_at < now() - interval '5 minutes'))
				  AND (a.status <> 'failed' OR COALESCE(a.last_error_code,'') NOT IN ('needs_reconnect','missing_permission','resource_unlinked'))
				ORDER BY a.updated_at LIMIT 200`)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			var out []supabasereconciler.Candidate
			for rows.Next() {
				var item supabasereconciler.Candidate
				if err := rows.Scan(&item.OrganizationID, &item.AssignmentID); err != nil {
					return nil, err
				}
				out = append(out, item)
			}
			return out, rows.Err()
		}, nil, d.Services.JobDispatch, logger)
	}
	if d.Infra.Ecosystem != nil {
		pool.Register(&scopedEnvironmentTeardownWorker{app: d.App}, 1)
		pool.Register(&scopedEnvironmentBootWorker{app: d.App}, 2)
		pool.Register(&scopedGitSyncBaseWorker{app: d.App}, 1)
	}

	var reaperW *evaluationworker.Reaper
	if vcsReg != nil && d.Infra.Ecosystem != nil {
		pool.Register(&scopedRepoInitWorker{app: d.App, broadcast: d.Services.Broadcast}, 1)
		pool.Register(&scopedNaokifileEvalWorker{app: d.App, broadcast: d.Services.Broadcast}, cfg.Jobs.NaokifileEval.Workers)
	}

	if cfg.Jobs.Enabled {
		reasons := missingJobPrereqs(d.Infra.Ecosystem, vcsReg)
		if len(reasons) > 0 {
			fmt.Fprintf(os.Stderr, "evaluation worker disabled: %s\n", strings.Join(reasons, "; "))
		} else {
			pool.Register(
				broadcastdecorators.WithTicketJobBroadcast(
					&scopedEvaluationWorker{app: d.App, log: logger},
					d.Services.Broadcast,
				),
				cfg.Jobs.Eval.Workers,
			)
			reaperW = evaluationworker.NewReaper(d.Infra.Ecosystem, jobQueue, evaluationworker.ReaperConfig{
				ReapAge: cfg.Jobs.ReaperStaleAge,
			}, nil)

			pool.Register(
				broadcastdecorators.WithTicketJobBroadcast(
					&scopedDecompositionWorker{app: d.App},
					d.Services.Broadcast,
				),
				cfg.Jobs.Decomposition.Workers,
			)

			if cfg.Jobs.Execution.TotalCount > 0 {
				pool.Register(
					broadcastdecorators.WithTicketJobBroadcast(
						&scopedExecutionWorker{app: d.App, log: logger},
						d.Services.Broadcast,
					),
					cfg.Jobs.Execution.TotalCount,
				)
			}

			if vcsReg != nil && cfg.Jobs.CodeReview.Enabled {
				pool.Register(
					broadcastdecorators.WithTicketJobBroadcast(
						&scopedCodeReviewWorker{app: d.App, log: logger},
						d.Services.Broadcast,
					),
					cfg.Jobs.CodeReview.Workers,
				)
			}
		}
	}

	d.Infra.WorkerPool = pool
	d.Infra.Reaper = reaperW
	if d.Infra.Ecosystem != nil && d.App != nil {
		var (
			listRunning environmentreaper.ListEnvironmentsFn
			exists      environmentreaper.ExistsFn
			markGone    environmentreaper.MarkGoneFn
		)
		// Whether this environment can be reconciled at all is the service's
		// declaration to make, not a type assertion's. Both drivers that could
		// answer it asked a node or a cloud API; docker's answer would be a map in
		// this process, which says "gone" for everything after a restart — and the
		// markGone below is a teardown. Same set of deployments as the assertion it
		// replaces, for a reason that is now written down where it is decided.
		if d.Infra.Ecosystem.Declaration().Supports(ecosystem.CapExistenceCheck) {
			reconciler := d.Infra.Ecosystem
			listRunning = func(ctx context.Context) ([]environmentreaper.EnvironmentCandidate, error) {
				// The delay excludes a row that has only just become RUNNING while
				// provider state is still propagating. The bounded batch keeps one
				// sweep from generating unbounded control-plane traffic. STOPPING is
				// included so a teardown whose worker died does not strand the row
				// there forever, holding the ticket's one active environment slot.
				rows, err := s.pg.Conn(ctx).QueryContext(ctx,
					`SELECT id, organization_id FROM orc_environments
					 WHERE status IN ('RUNNING','REBOOTING','STOPPING')
					   AND updated_at < now() - interval '2 minutes'
					 ORDER BY updated_at
					 LIMIT 100`)
				if err != nil {
					return nil, err
				}
				defer rows.Close()
				var out []environmentreaper.EnvironmentCandidate
				for rows.Next() {
					var row environmentreaper.EnvironmentCandidate
					if err := rows.Scan(&row.ID, &row.OrganizationID); err != nil {
						return nil, err
					}
					out = append(out, row)
				}
				return out, rows.Err()
			}
			exists = func(ctx context.Context, environmentID string) (bool, error) {
				return reconciler.Exists(ctx, ecosystem.EcosystemRef(environmentID))
			}
			markGone = func(ctx context.Context, orgID, environmentID string) error {
				scope := d.App.Container().NewScope()
				defer scope.Close()
				di.MustGet[input.ScopeContext](scope).SetOrganizationID(orgID)
				_, err := di.MustGet[interfaces.EnvironmentLifecycleService](scope).
					Teardown(ctx, environmentID)
				return err
			}
		}
		d.Infra.EnvironmentReaper = environmentreaper.New(
			func(ctx context.Context) ([]environmentreaper.EnvironmentCandidate, error) {
				rows, err := s.pg.Conn(ctx).QueryContext(ctx,
					`SELECT id, organization_id FROM orc_environments
					 WHERE status = 'RUNNING' AND expires_at IS NOT NULL AND expires_at < now()`)
				if err != nil {
					return nil, err
				}
				defer rows.Close()
				var out []environmentreaper.EnvironmentCandidate
				for rows.Next() {
					var row environmentreaper.EnvironmentCandidate
					if err := rows.Scan(&row.ID, &row.OrganizationID); err != nil {
						return nil, err
					}
					out = append(out, row)
				}
				return out, rows.Err()
			},
			func(ctx context.Context, orgID, environmentID string) error {
				scope := d.App.Container().NewScope()
				defer scope.Close()
				di.MustGet[input.ScopeContext](scope).SetOrganizationID(orgID)
				_, err := di.MustGet[*destroyenvironment.UseCase](scope).Execute(ctx, destroyenvironment.Command{EnvironmentID: environmentID})
				return err
			},
			listRunning,
			exists,
			markGone,
			environmentreaper.Config{},
			logger,
			previewSweep(d.Infra.PreviewLimits),
		)
	}
	return nil
}

// meteredCompleter uses the composition-root singleton in normal bootstrap.
// A minimal wire test intentionally skips RegisterAll, where no usage
// repository exists; preserve the repository-nil behavior for that fixture.
func meteredCompleter(r di.Resolver, pricing output.LLMPricingCatalog, logger output.Logger) interfaces.MeteredCompleter {
	if completer, err := di.Get[interfaces.MeteredCompleter](r); err == nil {
		return completer
	}
	return agentloopsvc.NewMeteredCompleter(nil, pricing, logger)
}

// previewSweep runs the preview-limit sweep on the reaper tick, when wired.
func previewSweep(limits interfaces.PreviewLimitsService) environmentreaper.SweepFn {
	if limits == nil {
		return nil
	}
	return limits.Sweep
}
