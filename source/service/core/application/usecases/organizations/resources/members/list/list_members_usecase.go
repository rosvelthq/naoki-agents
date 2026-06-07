package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs     output.OrganizationRepository
	accounts output.AccountRepository
}

func NewUseCase(orgs output.OrganizationRepository, accounts output.AccountRepository) *UseCase {
	return &UseCase{orgs: orgs, accounts: accounts}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
