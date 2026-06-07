package create

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/organizationmembership"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs       output.OrganizationRepository
	txMgr      output.TxManager
	membership organizationmembership.Service
}

func NewUseCase(
	orgs output.OrganizationRepository,
	txMgr output.TxManager,
	membership organizationmembership.Service,
) *UseCase {
	return &UseCase{
		orgs:       orgs,
		txMgr:      txMgr,
		membership: membership,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
