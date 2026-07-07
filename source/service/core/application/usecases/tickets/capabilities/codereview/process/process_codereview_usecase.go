package process

import (
	"naokiagents/service/core/application/interfaces"
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/ports/output"
)

type Config struct {
	Threshold int
}

func (c Config) threshold() int {
	if c.Threshold == 0 {
		return 70
	}
	return c.Threshold
}

type UseCase struct {
	vcs            output.VCSProviderRegistry
	tickets        output.TicketRepository
	trackers       output.TicketTrackerRepository
	ticketMove     ticketmove.TicketMoveService
	loop           agentloopsvc.AgentLoop
	broadcast      interfaces.BroadcastService
	workerActivity interfaces.WorkerActivityService
	llm            output.LLMClient
	webSearch      output.WebSearchProvider
	webFetch       output.WebFetchProvider
	cfg            Config
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	vcs output.VCSProviderRegistry,
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	loop agentloopsvc.AgentLoop,
	broadcast interfaces.BroadcastService,
	workerActivity interfaces.WorkerActivityService,
	llm output.LLMClient,
	webSearch output.WebSearchProvider,
	webFetch output.WebFetchProvider,
	ticketMove ticketmove.TicketMoveService,
	cfg Config,
) *UseCase {
	return &UseCase{
		vcs: vcs, tickets: tickets, trackers: trackers, ticketMove: ticketMove,
		loop: loop, broadcast: broadcast, workerActivity: workerActivity, llm: llm,
		webSearch: webSearch, webFetch: webFetch, cfg: cfg,
	}
}
