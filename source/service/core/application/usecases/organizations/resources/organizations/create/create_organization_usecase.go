package create

import (
	"naokiagents/service/core/application/interfaces"
	organizationprovision "naokiagents/service/core/application/services/organizationprovision"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs         output.OrganizationRepository
	txMgr        output.TxManager
	orgProvision organizationprovision.Service
}

func NewUseCase(
	orgs output.OrganizationRepository,
	txMgr output.TxManager,
	orgProvision organizationprovision.Service,
) *UseCase {
	return &UseCase{
		orgs:         orgs,
		txMgr:        txMgr,
		orgProvision: orgProvision,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
