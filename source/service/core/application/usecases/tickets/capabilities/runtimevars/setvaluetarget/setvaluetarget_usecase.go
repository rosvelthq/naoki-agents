package setvaluetarget

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	tickets output.TicketRepository
}

func NewUseCase(tickets output.TicketRepository) *UseCase {
	return &UseCase{tickets: tickets}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
