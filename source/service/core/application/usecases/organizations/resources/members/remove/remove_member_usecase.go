package remove

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs       output.OrganizationRepository
	prjMembers output.ProjectMemberRepository
	txMgr      output.TxManager
	currentOrg input.CurrentOrganization
	billing    interfaces.SubscriptionsService
}

func NewUseCase(orgs output.OrganizationRepository, prjMembers output.ProjectMemberRepository, txMgr output.TxManager, currentOrg input.CurrentOrganization, billing interfaces.SubscriptionsService) *UseCase {
	return &UseCase{orgs: orgs, prjMembers: prjMembers, txMgr: txMgr, currentOrg: currentOrg, billing: billing}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
