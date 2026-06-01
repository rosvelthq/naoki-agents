package inviteorgmember

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	InviteToken string
	InviteURL   string
}
