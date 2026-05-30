package apply

import (
	"naokiagents/service/core/application/interfaces"
	processexecution "naokiagents/service/core/application/usecases/tickets/execution/process"
)

type Command struct {
	interfaces.UseCaseBaseCommand

	JobID  string
	Result processexecution.Result
}
