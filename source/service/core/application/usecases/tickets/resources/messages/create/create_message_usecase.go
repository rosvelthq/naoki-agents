package create

import (
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets   output.TicketRepository
	broadcast interfaces.BroadcastService
}

func NewUseCase(tickets output.TicketRepository, broadcast interfaces.BroadcastService) *UseCase {
	return &UseCase{tickets: tickets, broadcast: broadcast}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
