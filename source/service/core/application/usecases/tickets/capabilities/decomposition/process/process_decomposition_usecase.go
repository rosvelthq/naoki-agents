package process

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/promptresolver"
	"naokiagents/service/core/ports/output"
)

// Config is the static configuration for [UseCase].
type Config struct {
	Model string
}

// UseCase runs the DECOMPOSITION agent LLM step.
type UseCase struct {
	llm            output.LLMClient
	completer      interfaces.MeteredCompleter
	broadcast      interfaces.BroadcastService
	tickets        output.TicketRepository
	trackers       output.TicketTrackerRepository
	links          output.VCSRepositoryLinkRepository
	events         output.TicketEventRepository
	promptResolver promptresolver.Service
	cfg            Config
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	llm output.LLMClient,
	completer interfaces.MeteredCompleter,
	broadcast interfaces.BroadcastService,
	tickets output.TicketRepository,
	trackers output.TicketTrackerRepository,
	links output.VCSRepositoryLinkRepository,
	events output.TicketEventRepository,
	promptResolver promptresolver.Service,
	cfg Config,
) *UseCase {
	return &UseCase{
		llm:            llm,
		completer:      completer,
		broadcast:      broadcast,
		tickets:        tickets,
		trackers:       trackers,
		links:          links,
		events:         events,
		promptResolver: promptResolver,
		cfg:            cfg,
	}
}
