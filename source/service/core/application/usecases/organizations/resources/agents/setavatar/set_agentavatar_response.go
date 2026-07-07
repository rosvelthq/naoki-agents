package setavatar

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	ObjectID  string
	SignedURL string
}
