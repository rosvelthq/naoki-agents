package previewinvite

import (
	"naokiagents/service/core/application/interfaces"
	organizationinvite "naokiagents/service/core/application/services/organizationinvite"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	invites organizationinvite.Service
	orgs    output.OrganizationRepository
}

func NewUseCase(invites organizationinvite.Service, orgs output.OrganizationRepository) *UseCase {
	return &UseCase{invites: invites, orgs: orgs}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
