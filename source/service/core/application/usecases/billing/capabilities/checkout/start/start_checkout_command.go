package start

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/billing"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	PlanCode string
	Interval billing.Interval
}
