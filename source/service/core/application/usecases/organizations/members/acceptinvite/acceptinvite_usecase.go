package acceptinvite

import (
	"naokiagents/service/core/application/interfaces"
	organizationinvite "naokiagents/service/core/application/services/organizationinvite"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs    output.OrganizationRepository
	invites organizationinvite.Service
	tokens  output.InviteTokenRepository
	txMgr   output.TxManager
}

func NewUseCase(
	orgs output.OrganizationRepository,
	invites organizationinvite.Service,
	tokens output.InviteTokenRepository,
	txMgr output.TxManager,
) *UseCase {
	return &UseCase{orgs: orgs, invites: invites, tokens: tokens, txMgr: txMgr}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
