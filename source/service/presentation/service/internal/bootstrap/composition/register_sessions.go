package composition

import (
	"context"
	"time"

	"naokiagents/service/core/application/interfaces"
	nfworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace"
	agentloophatsu "naokiagents/service/core/application/services/agentloop/engines/hatsu"
	"naokiagents/service/core/application/services/promptresolver"
	sessionagent "naokiagents/service/core/application/services/sessionagent"
	persistagent "naokiagents/service/core/application/services/sessions/persistagent"
	statekeeper "naokiagents/service/core/application/services/sessions/statekeeper"
	"naokiagents/service/core/application/services/sessions/turngate"
	rebootenvironment "naokiagents/service/core/application/usecases/orchestrator/capabilities/environments/reboot"
	answersessionmessage "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/answer"
	enqueuesession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/enqueue"
	forksession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/fork"
	interruptsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/interrupt"
	pressuresession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/pressure"
	rewindsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/rewind"
	sendsessionmessage "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/send"
	transitionsession "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/transition"
	versionmarks "naokiagents/service/core/application/usecases/tickets/capabilities/sessions/versionmarks"
	deletesessioninbound "naokiagents/service/core/application/usecases/tickets/resources/sessioninbounds/delete"
	listsessioninbounds "naokiagents/service/core/application/usecases/tickets/resources/sessioninbounds/list"
	updatesessioninbound "naokiagents/service/core/application/usecases/tickets/resources/sessioninbounds/update"
	createsession "naokiagents/service/core/application/usecases/tickets/resources/sessions/create"
	getsession "naokiagents/service/core/application/usecases/tickets/resources/sessions/get"
	listsessions "naokiagents/service/core/application/usecases/tickets/resources/sessions/list"
	buildimage "naokiagents/service/core/application/usecases/workspace/capabilities/images/build"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
)

func registerSessionUseCases(app *App, deps RegisterDeps) {
	sessionDirectives := func(r di.Resolver) func(context.Context, string, []string) (string, error) {
		prompts := di.MustGet[promptresolver.Service](r)
		return func(ctx context.Context, projectID string, repoLinkIDs []string) (string, error) {
			return prompts.ResolveDirectives(ctx, promptresolver.Input{
				ProjectID: projectID, RepoLinkIDs: repoLinkIDs, JobKind: sessionagent.SessionJobKind,
			})
		}
	}

	AddScoped(app, func(r di.Resolver) (interfaces.SessionAgentService, error) {
		var lifecycle interfaces.EnvironmentLifecycleService
		var appRetrier interface {
			RetryApp(context.Context, string) error
		}
		var envs output.EnvironmentRepository
		if uc, err := di.Get[interfaces.EnvironmentLifecycleService](r); err == nil {
			lifecycle = uc
		}
		if repo, err := di.Get[output.EnvironmentRepository](r); err == nil {
			envs = repo
		}
		if uc, err := di.Get[*rebootenvironment.UseCase](r); err == nil {
			appRetrier = uc
		}
		var writes interfaces.AssistantWritesService
		if w, err := di.Get[interfaces.AssistantWritesService](r); err == nil {
			writes = w
		}
		// The session agent edits repositories interactively, so it can be asked
		// to change the runtime — which lives only in the NAOKIFILE. Its build
		// hook is optional: without the image build usecase registered (API-only
		// process) the tool reports BUILD as unavailable instead of passing.
		var naokifileBuild nfworkspace.BuildFunc
		if uc, err := di.Get[*buildimage.UseCase](r); err == nil {
			naokifileBuild = uc.ToolBuildFunc(deps.Logger)
		}
		persistTimeout := time.Duration(deps.Sessions.PersistAgentTimeoutMins) * time.Minute
		if persistTimeout <= 0 {
			persistTimeout = 5 * time.Minute
		}
		usage := di.MustGet[output.LLMUsageRepository](r)
		persistAgent := persistagent.NewService(persistagent.Deps{
			LLM: deps.LLMRegistry.StrictRoutingClient(),
			Loop: newTrackedAgentLoop(agentloophatsu.Config{
				MaxIterations: 20,
				MaxWallClock:  persistTimeout,
			}, deps.Logger, usage, deps.PricingCatalog, di.MustGet[interfaces.MonthlyLLMLimitService](r)),
			// Optional PERSIST_AGENT_MODEL → turn model → SESSIONS DEFAULT_MODEL.
			Model:        deps.Sessions.PersistAgentModel,
			DefaultModel: deps.Sessions.DefaultModel,
			Timeout:      persistTimeout,
			Logger:       deps.Logger,
		})
		var (
			sessionMCPProvider output.MCPProvider
			sessionMCPServers  interfaces.MCPServersService
		)
		if deps.MCPEnabled {
			sessionMCPProvider = deps.MCPProvider
			sessionMCPServers = di.MustGet[interfaces.MCPServersService](r)
		}
		wallClock, _, err := config.LiveSessionsBudgets()
		if err != nil {
			return nil, err
		}
		return sessionagent.NewService(sessionagent.Deps{
			Writes:          writes,
			Lifecycle:       lifecycle,
			AppRetrier:      appRetrier,
			Supabase:        deps.SupabaseIntegrationService,
			Jobs:            deps.JobDispatch,
			Tickets:         di.MustGet[output.TicketRepository](r),
			Trackers:        di.MustGet[output.TicketTrackerRepository](r),
			Links:           di.MustGet[output.VCSRepositoryLinkRepository](r),
			Repositories:    deps.Platform.VCSRepository,
			Installations:   deps.Platform.VCSInstallation,
			VCS:             deps.VCSRegistry,
			Envs:            envs,
			RuntimeSettings: deps.Platform.OrgRuntimeSettings,
			Provider:        deps.Ecosystem,
			LLM:             deps.LLMRegistry.StrictRoutingClient(),
			Loop: newTrackedAgentLoop(agentloophatsu.Config{
				MaxIterations: deps.Sessions.MaxIterations,
				MaxWallClock:  wallClock,
			}, deps.Logger, usage, deps.PricingCatalog, di.MustGet[interfaces.MonthlyLLMLimitService](r)),
			NaokifileParser: deps.Parser,
			NaokifileBuild:  naokifileBuild,
			WebSearch:       deps.WebSearch,
			WebFetch:        deps.WebFetch,
			MCPProvider:     sessionMCPProvider,
			MCPServers:      sessionMCPServers,
			EnvTTL:          time.Duration(deps.Sessions.EnvTTLHours) * time.Hour,
			// BootWait must NOT track agent wall clock (that is hours). Zero →
			// sessionagent default 15m for environment readiness only.
			BootWait:          0,
			EnvironmentDomain: deps.EnvironmentDomain,
			PublicBaseURL:     deps.EnvironmentPublicBaseURL,
			PersistAgent:      persistAgent,
			UserMemory:        di.MustGet[interfaces.UserMemoryService](r),
			SessionMemory:     di.MustGet[interfaces.SessionMemoryService](r),
			Logger:            deps.Logger,
			// One cheap one-shot call after every turn, off the turn's path.
			StateKeeper: statekeeper.NewService(statekeeper.Deps{
				Completer: di.MustGet[interfaces.MeteredCompleter](r),
				LLM:       deps.LLMRegistry.StrictRoutingClient(),
				History:   conversationHistory{deps.Conversations},
				Tickets:   di.MustGet[output.TicketRepository](r),
				Model:     deps.Sessions.StateModel,
				Logger:    deps.Logger,
			}),
		}), nil
	})

	AddSingleton(app, func(di.Resolver) (interfaces.TurngateService, error) {
		return turngate.NewService(), nil
	})

	AddScoped(app, func(r di.Resolver) (*createsession.UseCase, error) {
		return createsession.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
			deps.Broadcast,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*getsession.UseCase, error) {
		return getsession.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listsessions.UseCase, error) {
		return listsessions.NewUseCase(
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*transitionsession.UseCase, error) {
		var lifecycle interfaces.EnvironmentLifecycleService
		var envs output.EnvironmentRepository
		if uc, err := di.Get[interfaces.EnvironmentLifecycleService](r); err == nil {
			lifecycle = uc
		}
		if repo, err := di.Get[output.EnvironmentRepository](r); err == nil {
			envs = repo
		}
		_, lease, err := config.LiveSessionsBudgets()
		if err != nil {
			return nil, err
		}
		return transitionsession.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
			envs,
			lifecycle,
			deps.Broadcast,
			lease,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*sendsessionmessage.UseCase, error) {
		var envs output.EnvironmentRepository
		if repo, err := di.Get[output.EnvironmentRepository](r); err == nil {
			envs = repo
		}
		_, lease, err := config.LiveSessionsBudgets()
		if err != nil {
			return nil, err
		}
		uc := sendsessionmessage.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			conversationHistory{deps.Conversations},
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			envs,
			di.MustGet[interfaces.SessionAgentService](r),
			deps.LLMRegistry.StrictRoutingClient(),
			di.MustGet[interfaces.TurngateService](r),
			sendsessionmessage.Options{
				DefaultModel:      deps.Sessions.DefaultModel,
				LeaseTimeout:      lease,
				MaxMessages:       deps.Sessions.MaxHistoryMessages,
				MaxHistoryTokens:  deps.Sessions.MaxHistoryTokens,
				EnvTTL:            time.Duration(deps.Sessions.EnvTTLHours) * time.Hour,
				EnvironmentDomain: deps.EnvironmentDomain,
				PublicBaseURL:     deps.EnvironmentPublicBaseURL,
			},
		).WithAttachments(di.MustGet[interfaces.MessageAttachmentsService](r)).WithEntitlements(di.MustGet[interfaces.EntitlementsService](r)).WithMonthlyLLMLimits(di.MustGet[interfaces.MonthlyLLMLimitService](r)).WithBroadcast(deps.Broadcast).
			WithDirectives(sessionDirectives(r)).
			WithMemory(di.MustGet[interfaces.UserMemoryService](r), di.MustGet[interfaces.SessionMemoryService](r), deps.Logger).WithModelPolicy(di.MustGet[interfaces.ModelPolicyService](r))
		if deps.Ecosystem != nil {
			uc.WithReferenceHints(deps.Ecosystem)
		}
		return uc, nil
	})
	AddScoped(app, func(r di.Resolver) (*answersessionmessage.UseCase, error) {
		var envs output.EnvironmentRepository
		if repo, err := di.Get[output.EnvironmentRepository](r); err == nil {
			envs = repo
		}
		_, lease, err := config.LiveSessionsBudgets()
		if err != nil {
			return nil, err
		}
		uc := answersessionmessage.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			conversationHistory{deps.Conversations},
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			envs,
			di.MustGet[interfaces.SessionAgentService](r),
			deps.LLMRegistry.StrictRoutingClient(),
			di.MustGet[interfaces.TurngateService](r),
			answersessionmessage.Options{
				DefaultModel:      deps.Sessions.DefaultModel,
				LeaseTimeout:      lease,
				MaxMessages:       deps.Sessions.MaxHistoryMessages,
				MaxHistoryTokens:  deps.Sessions.MaxHistoryTokens,
				EnvTTL:            time.Duration(deps.Sessions.EnvTTLHours) * time.Hour,
				EnvironmentDomain: deps.EnvironmentDomain,
				PublicBaseURL:     deps.EnvironmentPublicBaseURL,
			},
		).WithAttachments(di.MustGet[interfaces.MessageAttachmentsService](r)).WithBroadcast(deps.Broadcast).
			WithDirectives(sessionDirectives(r)).
			WithMemory(di.MustGet[interfaces.UserMemoryService](r), di.MustGet[interfaces.SessionMemoryService](r), deps.Logger).WithModelPolicy(di.MustGet[interfaces.ModelPolicyService](r))
		if deps.Ecosystem != nil {
			uc.WithReferenceHints(deps.Ecosystem)
		}
		return uc, nil
	})
	AddScoped(app, func(r di.Resolver) (*interruptsession.UseCase, error) {
		return interruptsession.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
			conversationHistory{deps.Conversations},
			di.MustGet[interfaces.TurngateService](r),
		), nil
	})
	// "Undo to here" puts the code back through the session's live workspace;
	// without an environment repository it rewinds the conversation only.
	AddScoped(app, func(r di.Resolver) (interfaces.SessionCodeRestoreService, error) {
		var envs output.EnvironmentRepository
		if repo, err := di.Get[output.EnvironmentRepository](r); err == nil {
			envs = repo
		}
		return sessionagent.NewCodeRestorer(sessionagent.RestoreDeps{
			Envs:         envs,
			Provider:     deps.Ecosystem,
			Repositories: deps.Platform.VCSRepository,
			VCS:          deps.VCSRegistry,
		}), nil
	})
	AddScoped(app, func(r di.Resolver) (*rewindsession.UseCase, error) {
		_, lease, err := config.LiveSessionsBudgets()
		if err != nil {
			return nil, err
		}
		return rewindsession.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
			deps.Conversations,
			di.MustGet[interfaces.SessionCodeRestoreService](r),
			rewindsession.Options{LeaseTimeout: lease, MaxMessages: deps.Sessions.MaxHistoryMessages},
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*forksession.UseCase, error) {
		_, lease, err := config.LiveSessionsBudgets()
		if err != nil {
			return nil, err
		}
		return forksession.NewUseCase(
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
			deps.Conversations,
			di.MustGet[*rewindsession.UseCase](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			deps.Platform.VCSInstallation,
			deps.VCSRegistry,
			deps.Broadcast,
			forksession.Options{LeaseTimeout: lease},
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*versionmarks.UseCase, error) {
		return versionmarks.NewUseCase(di.MustGet[*rewindsession.UseCase](r), deps.Conversations), nil
	})
	AddScoped(app, func(r di.Resolver) (*enqueuesession.UseCase, error) {
		return enqueuesession.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
			deps.Sessions.DefaultModel,
		).WithAttachments(di.MustGet[interfaces.MessageAttachmentsService](r)).WithEntitlements(di.MustGet[interfaces.EntitlementsService](r)).WithBroadcast(deps.Broadcast).WithModelPolicy(di.MustGet[interfaces.ModelPolicyService](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*pressuresession.UseCase, error) {
		return pressuresession.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*listsessioninbounds.UseCase, error) {
		return listsessioninbounds.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*updatesessioninbound.UseCase, error) {
		return updatesessioninbound.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
		).WithAttachments(di.MustGet[interfaces.MessageAttachmentsService](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*deletesessioninbound.UseCase, error) {
		return deletesessioninbound.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			di.MustGet[output.TicketMemberRepository](r),
			di.MustGet[output.SessionStateRepository](r),
		), nil
	})
}
