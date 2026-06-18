// Package process runs an EVALUATION job end-to-end: boot per-repo environments,
// clone, inventory, single LLM evaluation, then disconnect the group.
//
// Flow: docs/source/service/flows/jobs/run-ticket-evaluation.md
package process

import (
	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	"naokiagents/service/core/application/services/promptresolver"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/application/usecases/workspace/capabilities/runtime/shellsteps"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	envProvider    output.EnvironmentsProvider
	vcs            output.VCSProviderRegistry
	loop           agentloopsvc.AgentLoop
	broadcast      interfaces.BroadcastService
	workerActivity interfaces.WorkerActivityService
	llm            output.LLMClient
	webSearch      output.WebSearchProvider
	webFetch       output.WebFetchProvider
	tickets        output.TicketRepository
	trackers       output.TicketTrackerRepository
	links          output.VCSRepositoryLinkRepository
	installations  output.VCSInstallationRepository
	ticketMove     ticketmove.TicketMoveService
	promptResolver promptresolver.Service
	shellUC        *shellsteps.UseCase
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
	links output.VCSRepositoryLinkRepository,
	installations output.VCSInstallationRepository,
	ticketMove ticketmove.TicketMoveService,
	promptResolver promptresolver.Service,
	shellUC *shellsteps.UseCase,
) *UseCase {
	if shellUC == nil {
		shellUC = shellsteps.NewUseCase()
	}
	return &UseCase{
		envProvider:    envProvider,
		vcs:            vcs,
		loop:           loop,
		broadcast:      broadcast,
		workerActivity: workerActivity,
		llm:            llm,
		webSearch:      webSearch,
		webFetch:       webFetch,
		tickets:        tickets,
		trackers:       trackers,
		links:          links,
		installations:  installations,
		ticketMove:     ticketMove,
		promptResolver: promptResolver,
		shellUC:        shellUC,
	}
}
