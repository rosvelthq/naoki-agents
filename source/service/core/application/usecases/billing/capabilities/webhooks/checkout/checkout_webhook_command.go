package checkout

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/billing"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	billing.CheckoutState
}
