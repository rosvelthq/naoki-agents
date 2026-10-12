package update

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/llmmodelpolicy"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Catalog llmmodelpolicy.Catalog
}
