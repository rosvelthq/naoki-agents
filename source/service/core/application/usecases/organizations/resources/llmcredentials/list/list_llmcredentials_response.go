package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/llmcredential"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Credentials []llmcredential.View
}
