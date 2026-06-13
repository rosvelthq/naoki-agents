package list

import (
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	trackers output.TicketTrackerRepository
	tickets  output.TicketRepository
}

func NewUseCase(
	trackers output.TicketTrackerRepository,
	tickets output.TicketRepository,
) *UseCase {
	return &UseCase{trackers: trackers, tickets: tickets}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
