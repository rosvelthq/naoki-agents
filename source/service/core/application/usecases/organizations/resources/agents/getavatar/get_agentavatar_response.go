package getavatar

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	HasAvatar bool
	SignedURL string
}
