package publish

import (
	"naokiagents/service/core/application/interfaces"
	processexecution "naokiagents/service/core/application/usecases/tickets/execution/process"
)

type Command struct {
	interfaces.UseCaseBaseCommand

	// JobID is log context only — the marker keys off the attempt ID.
	JobID string

	Result processexecution.Result
}
