package composition

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	agenticprompt "naokiagents/service/core/application/library/agenticprompt"
	agenticagent "naokiagents/service/core/application/services/agenticagent"
	agentloophatsu "naokiagents/service/core/application/services/agentloop/engines/hatsu"
	"naokiagents/service/core/application/services/promptresolver"
	answeragenticmessage "naokiagents/service/core/application/usecases/tickets/capabilities/agentic/answer"
	sendagenticmessage "naokiagents/service/core/application/usecases/tickets/capabilities/agentic/send"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
)

func registerAgenticUseCases(app *App, deps RegisterDeps) {
	AddScoped(app, func(r di.Resolver) (interfaces.AgenticAgentService, error) {
		var dispatch interfaces.JobDispatchService
		if deps.JobsEnabled {
			dispatch = deps.JobDispatch
		}
		var (
			agenticMCPProvider output.MCPProvider
			agenticMCPServers  interfaces.MCPServersService
		)
		if deps.MCPEnabled {
			agenticMCPProvider = deps.MCPProvider
			agenticMCPServers = di.MustGet[interfaces.MCPServersService](r)
		}
		// Read-only: agentic inspects an environment a session or an execution
		// job already booted, and never provisions one of its own.
		var agenticEnvs output.EnvironmentRepository
		if deps.Ecosystem != nil {
			agenticEnvs = di.MustGet[output.EnvironmentRepository](r)
		}
		wallClock, _, err := config.LiveAgenticBudgets()
		if err != nil {
			return nil, err
		}
		return agenticagent.NewService(agenticagent.Deps{
			Reads:       di.MustGet[interfaces.AssistantReadsService](r),
			Writes:      di.MustGet[interfaces.AssistantWritesService](r),
			Tickets:     di.MustGet[output.TicketRepository](r),
			Trackers:    di.MustGet[output.TicketTrackerRepository](r),
			Dispatch:    dispatch,
			LLM:         deps.LLMRegistry.StrictRoutingClient(),
			WebSearch:   deps.WebSearch,
			WebFetch:    deps.WebFetch,
			MCPProvider: agenticMCPProvider,
			MCPServers:  agenticMCPServers,
			Envs:        agenticEnvs,
			Provider:    deps.Ecosystem,
			Loop: newTrackedAgentLoop(agentloophatsu.Config{
				MaxIterations: deps.Agentic.MaxIterations,
				MaxWallClock:  wallClock,
			}, deps.Logger, di.MustGet[output.LLMUsageRepository](r), deps.PricingCatalog, di.MustGet[interfaces.MonthlyLLMLimitService](r)),
		}), nil
	})

	AddScoped(app, func(r di.Resolver) (*sendagenticmessage.UseCase, error) {
		prompts := di.MustGet[promptresolver.Service](r)
		resolveSystem := func(ctx context.Context, agentID, projectID string, repoLinkIDs []string, tk *ticket.Ticket) (string, error) {
			return prompts.ResolveSystem(ctx, promptresolver.Input{
				AgentID:     agentID,
				ProjectID:   projectID,
				RepoLinkIDs: repoLinkIDs,
				JobKind:     agenticprompt.JobKind,
				Ticket:      tk,
			})
		}
		_, lease, err := config.LiveAgenticBudgets()
		if err != nil {
			return nil, err
		}
		uc := sendagenticmessage.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			conversationHistory{deps.Conversations},
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			di.MustGet[output.OrgAgentRepository](r),
			resolveSystem,
			di.MustGet[interfaces.AgenticAgentService](r),
			di.MustGet[output.AgenticThreadLeaseRepository](r),
			deps.Broadcast,
			deps.LLMRegistry.StrictRoutingClient(),
			deps.Logger,
			di.MustGet[interfaces.TurngateService](r),
			sendagenticmessage.Options{
				DefaultModel:     deps.Agentic.DefaultModel,
				MaxMessages:      deps.Agentic.MaxHistoryMessages,
				MaxHistoryTokens: deps.Agentic.MaxHistoryTokens,
				LeaseTimeout:     lease,
			},
		).WithAttachments(di.MustGet[interfaces.MessageAttachmentsService](r)).WithEntitlements(di.MustGet[interfaces.EntitlementsService](r)).WithMonthlyLLMLimits(di.MustGet[interfaces.MonthlyLLMLimitService](r)).WithModelPolicy(di.MustGet[interfaces.ModelPolicyService](r))
		if deps.Ecosystem != nil {
			uc.WithReferenceHints(deps.Ecosystem, di.MustGet[output.EnvironmentRepository](r))
		}
		return uc, nil
	})
	AddScoped(app, func(r di.Resolver) (*answeragenticmessage.UseCase, error) {
		prompts := di.MustGet[promptresolver.Service](r)
		resolveSystem := func(ctx context.Context, agentID, projectID string, repoLinkIDs []string, tk *ticket.Ticket) (string, error) {
			return prompts.ResolveSystem(ctx, promptresolver.Input{
				AgentID:     agentID,
				ProjectID:   projectID,
				RepoLinkIDs: repoLinkIDs,
				JobKind:     agenticprompt.JobKind,
				Ticket:      tk,
			})
		}
		_, lease, err := config.LiveAgenticBudgets()
		if err != nil {
			return nil, err
		}
		uc := answeragenticmessage.NewUseCase(
			di.MustGet[output.TicketRepository](r),
			conversationHistory{deps.Conversations},
			di.MustGet[output.TicketTrackerRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			di.MustGet[output.OrgAgentRepository](r),
			resolveSystem,
			di.MustGet[interfaces.AgenticAgentService](r),
			di.MustGet[output.AgenticThreadLeaseRepository](r),
			deps.Broadcast,
			deps.LLMRegistry.StrictRoutingClient(),
			deps.Logger,
			di.MustGet[interfaces.TurngateService](r),
			answeragenticmessage.Options{
				DefaultModel:     deps.Agentic.DefaultModel,
				MaxMessages:      deps.Agentic.MaxHistoryMessages,
				MaxHistoryTokens: deps.Agentic.MaxHistoryTokens,
				LeaseTimeout:     lease,
			},
		).WithAttachments(di.MustGet[interfaces.MessageAttachmentsService](r)).WithModelPolicy(di.MustGet[interfaces.ModelPolicyService](r))
		if deps.Ecosystem != nil {
			uc.WithReferenceHints(deps.Ecosystem, di.MustGet[output.EnvironmentRepository](r))
		}
		return uc, nil
	})
}
