package delete

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets  output.TicketRepository
	overlays output.TicketVariableOverlayRepository
}

func NewUseCase(tickets output.TicketRepository, overlays output.TicketVariableOverlayRepository) *UseCase {
	return &UseCase{tickets: tickets, overlays: overlays}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
