// Package process runs an EVALUATION job end-to-end: boot per-repo environments,
// clone, inventory, single LLM evaluation, then disconnect the group.
//
// Flow: docs/source/service/flows/jobs/run-ticket-evaluation.md
package process

import (
	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/dependencyanalyzer"
	"naokiagents/service/core/application/services/promptresolver"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/application/usecases/workspace/capabilities/runtime/shellsteps"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	envProvider        output.EnvironmentsProvider
	vcs                output.VCSProviderRegistry
	loop               agentloopsvc.AgentLoop
	broadcast          interfaces.BroadcastService
	workerActivity     interfaces.WorkerActivityService
	llm                output.LLMClient
	webSearch          output.WebSearchProvider
	webFetch           output.WebFetchProvider
	tickets            output.TicketRepository
	trackers           output.TicketTrackerRepository
	events             output.TicketEventRepository
	projects           output.ProjectRepository
	links              output.VCSRepositoryLinkRepository
	installations      output.VCSInstallationRepository
	imageBuilds        output.RepoImageBuildRepository
	ticketMove         ticketmove.TicketMoveService
	dependencyAnalyzer dependencyanalyzer.Service
	promptResolver     promptresolver.Service
	shellUC            *shellsteps.UseCase
	mcpProvider        output.MCPProvider
	mcpServers         interfaces.MCPServersService
	log                output.Logger
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	envProvider output.EnvironmentsProvider,
	vcs output.VCSProviderRegistry,
	loop agentloopsvc.AgentLoop,
	broadcast interfaces.BroadcastService,
	workerActivity interfaces.WorkerActivityService,
	llm output.LLMClient,
	webSearch output.WebSearchProvider,
	webFetch output.WebFetchProvider,
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	events output.TicketEventRepository,
	projects output.ProjectRepository,
	links output.VCSRepositoryLinkRepository,
	installations output.VCSInstallationRepository,
	ticketMove ticketmove.TicketMoveService,
	dependencyAnalyzer dependencyanalyzer.Service,
	promptResolver promptresolver.Service,
	shellUC *shellsteps.UseCase,
	imageBuilds output.RepoImageBuildRepository,
) *UseCase {
	if shellUC == nil {
		shellUC = shellsteps.NewUseCase()
	}
	return &UseCase{
		envProvider:        envProvider,
		vcs:                vcs,
		loop:               loop,
		broadcast:          broadcast,
		workerActivity:     workerActivity,
		llm:                llm,
		webSearch:          webSearch,
		webFetch:           webFetch,
		tickets:            tickets,
		trackers:           trackers,
		events:             events,
		projects:           projects,
		links:              links,
		installations:      installations,
		imageBuilds:        imageBuilds,
		ticketMove:         ticketMove,
		dependencyAnalyzer: dependencyAnalyzer,
		promptResolver:     promptResolver,
		shellUC:            shellUC,
		log:                output.Discard,
	}
}

func (u *UseCase) WithLogger(l output.Logger) *UseCase {
	if l != nil {
		u.log = l
	}
	return u
}

// WithMCP enables the MCP meta-tools for the evaluation loop. Both must
// be non-nil for the tools to be injected (kill-switch: pass nil).
func (u *UseCase) WithMCP(provider output.MCPProvider, servers interfaces.MCPServersService) *UseCase {
	u.mcpProvider = provider
	u.mcpServers = servers
	return u
}
