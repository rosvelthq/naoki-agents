package composition

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	agentloophatsu "naokiagents/service/core/application/services/agentloop/engines/hatsu"
	assistantplan "naokiagents/service/core/application/services/chat/assistantplan"
	assistantwrites "naokiagents/service/core/application/services/chat/assistantwrites"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	sendchatmessage "naokiagents/service/core/application/usecases/chat/capabilities/messages/send"
	archiveconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/archive"
	createconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/create"
	getconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/get"
	listconversations "naokiagents/service/core/application/usecases/chat/resources/conversations/list"
	updateconversation "naokiagents/service/core/application/usecases/chat/resources/conversations/update"
	getchatmessage "naokiagents/service/core/application/usecases/chat/resources/messages/get"
	listchatmessages "naokiagents/service/core/application/usecases/chat/resources/messages/list"
	createagent "naokiagents/service/core/application/usecases/organizations/resources/agents/create"
	deleteagent "naokiagents/service/core/application/usecases/organizations/resources/agents/delete"
	linkagentskill "naokiagents/service/core/application/usecases/organizations/resources/agents/linkskill"
	listagents "naokiagents/service/core/application/usecases/organizations/resources/agents/list"
	unlinkagentskill "naokiagents/service/core/application/usecases/organizations/resources/agents/unlinkskill"
	updateagent "naokiagents/service/core/application/usecases/organizations/resources/agents/update"
	createdirective "naokiagents/service/core/application/usecases/organizations/resources/directives/create"
	deletedirective "naokiagents/service/core/application/usecases/organizations/resources/directives/delete"
	listorgdirectives "naokiagents/service/core/application/usecases/organizations/resources/directives/list"
	updatedirective "naokiagents/service/core/application/usecases/organizations/resources/directives/update"
	createskill "naokiagents/service/core/application/usecases/organizations/resources/skills/create"
	deleteskill "naokiagents/service/core/application/usecases/organizations/resources/skills/delete"
	listskills "naokiagents/service/core/application/usecases/organizations/resources/skills/list"
	updateskill "naokiagents/service/core/application/usecases/organizations/resources/skills/update"
	createbacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/create"
	generatebacklog "naokiagents/service/core/application/usecases/projects/capabilities/backlog/generate"
	mcpoauthstart "naokiagents/service/core/application/usecases/projects/capabilities/mcpoauth/start"
	mcpdelete "naokiagents/service/core/application/usecases/projects/resources/mcpservers/delete"
	mcplink "naokiagents/service/core/application/usecases/projects/resources/mcpservers/link"
	mcplist "naokiagents/service/core/application/usecases/projects/resources/mcpservers/list"
	mcpunlink "naokiagents/service/core/application/usecases/projects/resources/mcpservers/unlink"
	mcpupsert "naokiagents/service/core/application/usecases/projects/resources/mcpservers/upsert"
	createproject "naokiagents/service/core/application/usecases/projects/resources/projects/create"
	deleteproject "naokiagents/service/core/application/usecases/projects/resources/projects/delete"
	listprojects "naokiagents/service/core/application/usecases/projects/resources/projects/list"
	updateproject "naokiagents/service/core/application/usecases/projects/resources/projects/update"
	createsession "naokiagents/service/core/application/usecases/tickets/resources/sessions/create"
	createticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/create"
	deleteticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/delete"
	updateticket "naokiagents/service/core/application/usecases/tickets/resources/tickets/update"
	startoauth "naokiagents/service/core/application/usecases/vcs/capabilities/oauth/start"
	listinstallations "naokiagents/service/core/application/usecases/vcs/resources/installations/list"
	createlink "naokiagents/service/core/application/usecases/vcs/resources/links/create"
	listrepolinks "naokiagents/service/core/application/usecases/vcs/resources/links/list"
	initializerepo "naokiagents/service/core/application/usecases/vcs/resources/repositories/initialize"
	listforinstallation "naokiagents/service/core/application/usecases/vcs/resources/repositories/listforinstallation"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
	"naokiagents/service/presentation/service/internal/bootstrap/config"
)

// registerAssistantWrites registers the write-tool service shared by chat,
// sessions and agentic. The three differ in which surface they ask for
// (Tools / SessionTools / TicketTools), not in what is wired: the use cases are
// registered unconditionally, and a partial dependency set would leave a session
// unable to author agents and skills.
//
// Write tools delegate to the org-scoped use cases resolved from the same
// scope, so they inherit the request's organization automatically. Optional
// hosted-VCS use cases are wired only when configured; the GitHub tools then
// report "not configured" instead of panicking.
func registerAssistantWrites(app *App, deps RegisterDeps) {
	AddScoped(app, func(r di.Resolver) (interfaces.AssistantWritesService, error) {
		createSession := di.MustGet[*createsession.UseCase](r)
		wd := assistantwrites.Deps{
			CreateTicket: di.MustGet[*createticket.UseCase](r),
			CreateSession: assistantwrites.StartSessionFunc(func(ctx context.Context, cmd assistantwrites.StartSessionCommand) (assistantwrites.StartSessionResponse, error) {
				created, err := createSession.Execute(ctx, createsession.Command{
					AccountID: cmd.AccountID, ProjectID: cmd.ProjectID, Name: cmd.Name, Description: cmd.Description,
				})
				return assistantwrites.StartSessionResponse{ID: created.ID, Name: created.Name}, err
			}),
			UpdateTicket:    di.MustGet[*updateticket.UseCase](r),
			DeleteTicket:    di.MustGet[*deleteticket.UseCase](r),
			TicketMove:      di.MustGet[ticketmove.TicketMoveService](r),
			Tickets:         di.MustGet[output.TicketRepository](r),
			Trackers:        di.MustGet[output.TicketTrackerRepository](r),
			Permissions:     di.MustGet[output.PermissionEnforcer](r),
			Conversations:   deps.Conversations,
			OrganizationID:  di.MustGet[input.CurrentOrganization](r).ID(),
			CreateProject:   di.MustGet[*createproject.UseCase](r),
			UpdateProject:   di.MustGet[*updateproject.UseCase](r),
			DeleteProject:   di.MustGet[*deleteproject.UseCase](r),
			ListProjects:    di.MustGet[*listprojects.UseCase](r),
			Projects:        di.MustGet[output.ProjectRepository](r),
			Templates:       deps.Platform.Template,
			CreateAgent:     di.MustGet[*createagent.UseCase](r),
			UpdateAgent:     di.MustGet[*updateagent.UseCase](r),
			DeleteAgent:     di.MustGet[*deleteagent.UseCase](r),
			ListAgents:      di.MustGet[*listagents.UseCase](r),
			LinkSkill:       di.MustGet[*linkagentskill.UseCase](r),
			UnlinkSkill:     di.MustGet[*unlinkagentskill.UseCase](r),
			CreateDirective: di.MustGet[*createdirective.UseCase](r),
			UpdateDirective: di.MustGet[*updatedirective.UseCase](r),
			DeleteDirective: di.MustGet[*deletedirective.UseCase](r),
			ListDirectives:  di.MustGet[*listorgdirectives.UseCase](r),
			CreateSkill:     di.MustGet[*createskill.UseCase](r),
			UpdateSkill:     di.MustGet[*updateskill.UseCase](r),
			DeleteSkill:     di.MustGet[*deleteskill.UseCase](r),
			ListSkills:      di.MustGet[*listskills.UseCase](r),
			UpsertMCPServer: di.MustGet[*mcpupsert.UseCase](r),
			DeleteMCPServer: di.MustGet[*mcpdelete.UseCase](r),
			ListMCPServers:  di.MustGet[*mcplist.UseCase](r),
			LinkMCPServer:   di.MustGet[*mcplink.UseCase](r),
			UnlinkMCPServer: di.MustGet[*mcpunlink.UseCase](r),
			Log:             deps.Logger,
		}
		if uc, err := di.Get[*mcpoauthstart.UseCase](r); err == nil {
			wd.StartMCPOAuth = uc
		}
		if uc, err := di.Get[*initializerepo.UseCase](r); err == nil {
			wd.InitializeRepo = uc
		}
		if uc, err := di.Get[*startoauth.UseCase](r); err == nil {
			wd.StartGitHubOAuth = uc
		}
		if uc, err := di.Get[*listinstallations.UseCase](r); err == nil {
			wd.ListGitHubInstallations = uc
		}
		if uc, err := di.Get[*listforinstallation.UseCase](r); err == nil {
			wd.ListGitHubRepos = uc
		}
		if uc, err := di.Get[*createlink.UseCase](r); err == nil {
			wd.LinkGitHubRepo = uc
		}
		if uc, err := di.Get[*listrepolinks.UseCase](r); err == nil {
			wd.ListProjectLinks = uc
		}
		return assistantwrites.NewService(wd), nil
	})
}

func registerChatUseCases(app *App, deps RegisterDeps) {
	AddScoped(app, func(r di.Resolver) (*createconversation.UseCase, error) {
		return createconversation.NewUseCase(di.MustGet[output.ChatRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*getconversation.UseCase, error) {
		return getconversation.NewUseCase(di.MustGet[output.ChatRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*listconversations.UseCase, error) {
		return listconversations.NewUseCase(di.MustGet[output.ChatRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*updateconversation.UseCase, error) {
		return updateconversation.NewUseCase(di.MustGet[output.ChatRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*archiveconversation.UseCase, error) {
		return archiveconversation.NewUseCase(di.MustGet[output.ChatRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*listchatmessages.UseCase, error) {
		return listchatmessages.NewUseCase(di.MustGet[output.ChatRepository](r)), nil
	})
	AddScoped(app, func(r di.Resolver) (*getchatmessage.UseCase, error) {
		return getchatmessage.NewUseCase(di.MustGet[output.ChatRepository](r)), nil
	})

	AddScoped(app, func(r di.Resolver) (interfaces.AssistantPlanService, error) {
		return assistantplan.NewService(
			di.MustGet[*generatebacklog.UseCase](r),
			di.MustGet[*createbacklog.UseCase](r),
			deps.Logger,
		), nil
	})

	AddScoped(app, func(r di.Resolver) (*sendchatmessage.UseCase, error) {
		var (
			mcpProvider output.MCPProvider
			mcpServers  interfaces.MCPServersService
		)
		if deps.MCPEnabled {
			mcpProvider = deps.MCPProvider
			mcpServers = di.MustGet[interfaces.MCPServersService](r)
		}
		wallClock, lease, err := config.LiveChatBudgets()
		if err != nil {
			return nil, err
		}
		uc := sendchatmessage.NewUseCase(
			di.MustGet[output.ChatRepository](r),
			conversationHistory{deps.Conversations},
			newTrackedAgentLoop(agentloophatsu.Config{
				MaxIterations: deps.Chat.MaxIterations,
				MaxWallClock:  wallClock,
			}, deps.Logger, di.MustGet[output.LLMUsageRepository](r), deps.PricingCatalog, di.MustGet[interfaces.MonthlyLLMLimitService](r)),
			deps.LLMRegistry.StrictRoutingClient(),
			di.MustGet[interfaces.AssistantReadsService](r),
			di.MustGet[interfaces.AssistantWritesService](r),
			di.MustGet[interfaces.AssistantPlanService](r),
			deps.WebSearch,
			di.MustGet[interfaces.MessageAttachmentsService](r),
			di.MustGet[interfaces.TurngateService](r),
			sendchatmessage.Options{
				DefaultModel:     deps.Chat.DefaultModel,
				LeaseTimeout:     lease,
				MaxMessages:      deps.Chat.MaxHistoryMessages,
				MaxHistoryTokens: deps.Chat.MaxHistoryTokens,
			},
		).WithMCP(mcpProvider, mcpServers).WithEntitlements(di.MustGet[interfaces.EntitlementsService](r)).WithMonthlyLLMLimits(di.MustGet[interfaces.MonthlyLLMLimitService](r))
		// Platform memory is optional for chat composition; without it the
		// assistant retains today's prompt and tool surface.
		if help, err := di.Get[interfaces.AssistantHelpService](r); err == nil {
			uc.WithHelpTopics(help, deps.Logger)
		}
		uc.WithMemory(di.MustGet[interfaces.UserMemoryService](r), deps.Logger)
		uc.WithOrganizationMemory(di.MustGet[interfaces.AssistantMemoryService](r), deps.Logger)
		uc.WithStatus(di.MustGet[interfaces.AssistantStatusService](r))
		uc.WithModelPolicy(di.MustGet[interfaces.ModelPolicyService](r))
		return uc, nil
	})
}
