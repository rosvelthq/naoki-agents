package get

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	HasLogo   bool
	SignedURL string
}
