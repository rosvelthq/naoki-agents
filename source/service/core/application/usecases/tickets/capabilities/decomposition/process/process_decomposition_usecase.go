package process

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// Config is the static configuration for [UseCase].
type Config struct {
	Model string
}

// UseCase runs the DECOMPOSITION agent LLM step.
type UseCase struct {
	llm       output.LLMClient
	broadcast interfaces.BroadcastService
	tickets   output.TicketRepository
	events    output.TicketEventRepository
	cfg       Config
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(
	llm output.LLMClient,
	broadcast interfaces.BroadcastService,
	tickets output.TicketRepository,
	events output.TicketEventRepository,
	cfg Config,
) *UseCase {
	return &UseCase{
		llm:       llm,
		broadcast: broadcast,
		tickets:   tickets,
		events:    events,
		cfg:       cfg,
	}
}
