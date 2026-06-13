package delete

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

type UseCase struct {
	trackers output.TicketTrackerRepository
}

func NewUseCase(trackers output.TicketTrackerRepository) *UseCase {
	return &UseCase{trackers: trackers}
}
