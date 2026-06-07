package create

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	orgRls      output.OrgRoleRepository
	tokens      output.InviteTokenRepository
	dispatch    interfaces.JobDispatchService
	txMgr       output.TxManager
	callbackURL string
	mailFrom    string
}

func NewUseCase(
	orgRls output.OrgRoleRepository,
	tokens output.InviteTokenRepository,
	dispatch interfaces.JobDispatchService,
	txMgr output.TxManager,
	callbackURL string,
	mailFrom string,
) *UseCase {
	return &UseCase{orgRls: orgRls, tokens: tokens, dispatch: dispatch, txMgr: txMgr, callbackURL: callbackURL, mailFrom: mailFrom}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
