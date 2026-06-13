package process

import (
	"naokiagents/service/core/application/interfaces"
	decomplib "naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/library"
)

type ChildTicket = decomplib.ChildTicket

// Response is everything the apply step needs to persist and enqueue.
type Response struct {
	interfaces.UseCaseBaseResponse
	JobID     string
	ParentID  string
	Children  []ChildTicket
	Summary   string
	Reasoning string
}
