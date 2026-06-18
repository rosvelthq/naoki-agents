package apply

import (
	"naokiagents/service/core/application/interfaces"
	decomplib "naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/library"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	JobID          string
	ParentID       string
	EvaluationRef  string
	Children       []decomplib.ChildTicket
	Summary        string
	Reasoning      string
}
