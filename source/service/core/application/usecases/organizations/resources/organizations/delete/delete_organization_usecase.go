package delete

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs       output.OrganizationRepository
	currentOrg input.CurrentOrganization
}

func NewUseCase(orgs output.OrganizationRepository, currentOrg input.CurrentOrganization) *UseCase {
	return &UseCase{orgs: orgs, currentOrg: currentOrg}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
