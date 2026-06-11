package apply

import (
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	applib "naokiagents/service/core/application/usecases/tickets/decomposition/apply/library"
	"naokiagents/service/core/domain/ticketdecomposition"
	"naokiagents/service/core/domain/ticketevent"
)

type DecomposedAppendRequest struct {
	TicketID string
	Status   ticketevent.Status
	JobID    string
	Attempt  ticketdecomposition.Attempt
}

var _ interfaces.TicketEventAppendRequest = DecomposedAppendRequest{}

func (DecomposedAppendRequest) Kind() ticketevent.Kind { return ticketevent.KindDecomposed }

func (r DecomposedAppendRequest) RequestTicketID() string { return r.TicketID }

func (r DecomposedAppendRequest) RequestJobID() string {
	if r.JobID != "" {
		return r.JobID
	}
	return r.Attempt.JobID
}

func (r DecomposedAppendRequest) RequestStatus() ticketevent.Status {
	if r.Status != "" {
		return r.Status
	}
	return ticketevent.StatusSucceeded
}

func (r DecomposedAppendRequest) PayloadBytes() ([]byte, error) {
	if r.TicketID == "" {
		return nil, fmt.Errorf("decomposed append: ticket id required")
	}
	return json.Marshal(applib.BuildDecomposedPayload(r.Attempt))
}
