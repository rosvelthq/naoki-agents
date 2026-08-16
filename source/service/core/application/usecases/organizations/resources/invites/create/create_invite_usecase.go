package create

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgRls       output.OrgRoleRepository
	tokens       output.InviteTokenRepository
	dispatch     interfaces.JobDispatchService
	txMgr        output.TxManager
	org          input.CurrentOrganization
	entitlements interfaces.EntitlementsService
	callbackURL  string
	mailFrom     string
}

func NewUseCase(
	orgRls output.OrgRoleRepository,
	tokens output.InviteTokenRepository,
	dispatch interfaces.JobDispatchService,
	txMgr output.TxManager,
	org input.CurrentOrganization,
	entitlements interfaces.EntitlementsService,
	callbackURL string,
	mailFrom string,
) *UseCase {
	if org == nil {
		panic("create: current organization is required")
	}
	if entitlements == nil {
		panic("create: entitlements service is required")
	}
	return &UseCase{
		orgRls:       orgRls,
		tokens:       tokens,
		dispatch:     dispatch,
		txMgr:        txMgr,
		org:          org,
		entitlements: entitlements,
		callbackURL:  callbackURL,
		mailFrom:     mailFrom,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
