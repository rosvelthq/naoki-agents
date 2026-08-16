package get

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/billing"
)

type Response struct {
	interfaces.UseCaseBaseResponse
	Subscription billing.Subscription
}
