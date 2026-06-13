package create

import (
	"naokiagents/service/core/application/interfaces"

	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	projects output.ProjectRepository
	trackers output.TicketTrackerRepository
}

func NewUseCase(
	projects output.ProjectRepository,
	trackers output.TicketTrackerRepository,
) *UseCase {
	return &UseCase{projects: projects, trackers: trackers}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
