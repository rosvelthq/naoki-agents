package inviteorgmember

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResult
	InviteToken string
	InviteURL   string
}
