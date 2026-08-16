package create

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	projects     output.ProjectRepository
	trackers     output.TicketTrackerRepository
	org          input.CurrentOrganization
	entitlements interfaces.EntitlementsService
}

func NewUseCase(
	projects output.ProjectRepository,
	trackers output.TicketTrackerRepository,
	org input.CurrentOrganization,
	entitlements interfaces.EntitlementsService,
) *UseCase {
	if org == nil {
		panic("create: current organization is required")
	}
	if entitlements == nil {
		panic("create: entitlements service is required")
	}
	return &UseCase{projects: projects, trackers: trackers, org: org, entitlements: entitlements}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
