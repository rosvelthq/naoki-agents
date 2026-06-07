package update

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs output.OrganizationRepository
}

func NewUseCase(orgs output.OrganizationRepository) *UseCase {
	return &UseCase{orgs: orgs}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
