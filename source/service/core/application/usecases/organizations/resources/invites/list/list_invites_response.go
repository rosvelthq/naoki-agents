package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/invite"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Invitations []invite.InviteToken
}
