package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

type UseCase struct {
	projects output.ProjectRepository
	trackers output.TicketTrackerRepository
}

func NewUseCase(projects output.ProjectRepository, trackers output.TicketTrackerRepository) *UseCase {
	return &UseCase{projects: projects, trackers: trackers}
}
