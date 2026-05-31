package check

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/outbound"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	Scope outbound.Scope
}
