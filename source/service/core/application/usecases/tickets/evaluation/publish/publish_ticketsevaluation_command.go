package publish

import (
	"naokiagents/service/core/application/interfaces"
	processevaluation "naokiagents/service/core/application/usecases/tickets/evaluation/process"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	JobID  string
	Response processevaluation.Response
}
