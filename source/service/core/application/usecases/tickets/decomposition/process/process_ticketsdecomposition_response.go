package process

import (
	"naokiagents/service/core/application/interfaces"
	proclib "naokiagents/service/core/application/usecases/tickets/decomposition/process/library"
)

type ChildTicket = proclib.ChildTicket

// Result is everything the apply step needs to persist and enqueue.
type Result struct {
	interfaces.UseCaseBaseResult
	JobID     string
	ParentID  string
	Children  []ChildTicket
	Summary   string
	Reasoning string
}
