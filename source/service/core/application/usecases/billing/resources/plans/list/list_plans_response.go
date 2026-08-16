package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/billing"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Plans []billing.Package
}
