package accept

import (
	"naokiagents/service/core/application/interfaces"
	organizationinvite "naokiagents/service/core/application/services/organizationinvite"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgs         output.OrganizationRepository
	invites      organizationinvite.Service
	tokens       output.InviteTokenRepository
	txMgr        output.TxManager
	entitlements interfaces.EntitlementsService
	billing      interfaces.SubscriptionsService
}

func NewUseCase(
	orgs output.OrganizationRepository,
	invites organizationinvite.Service,
	tokens output.InviteTokenRepository,
	txMgr output.TxManager,
	entitlements interfaces.EntitlementsService,
	billing interfaces.SubscriptionsService,
) *UseCase {
	if entitlements == nil {
		panic("accept: entitlements service is required")
	}
	return &UseCase{orgs: orgs, invites: invites, tokens: tokens, txMgr: txMgr, entitlements: entitlements, billing: billing}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
