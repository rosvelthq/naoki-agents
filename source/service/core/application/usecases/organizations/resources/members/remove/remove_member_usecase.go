package remove

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs       output.OrganizationRepository
	prjMembers output.ProjectMemberRepository
	txMgr      output.TxManager
}

func NewUseCase(orgs output.OrganizationRepository, prjMembers output.ProjectMemberRepository, txMgr output.TxManager) *UseCase {
	return &UseCase{orgs: orgs, prjMembers: prjMembers, txMgr: txMgr}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
