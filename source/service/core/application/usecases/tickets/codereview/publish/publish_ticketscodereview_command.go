package publish

import (
	"naokiagents/service/core/application/interfaces"
	processcodereview "naokiagents/service/core/application/usecases/tickets/codereview/process"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	JobID  string
	Response processcodereview.Response
}
