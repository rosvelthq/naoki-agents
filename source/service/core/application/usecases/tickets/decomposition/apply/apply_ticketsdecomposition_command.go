package apply

import (
	"naokiagents/service/core/application/interfaces"
	processdecomposition "naokiagents/service/core/application/usecases/tickets/decomposition/process"
)

// Command forwards the worker's Result.
type Command struct {
	interfaces.UseCaseBaseCommand
	JobID  string
	Result processdecomposition.Result
}
