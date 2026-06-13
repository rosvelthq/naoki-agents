package library

import (
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	evalpayload "naokiagents/service/core/application/library/ticketeventappend/evaluated"
	"naokiagents/service/core/domain/ticketevent"
)

type EvaluatedAppendRequest struct {
	TicketID string
	Status   ticketevent.Status
	JobID    string
	Payload  evalpayload.Payload
}

var _ interfaces.TicketEventAppendRequest = EvaluatedAppendRequest{}

func (EvaluatedAppendRequest) Kind() ticketevent.Kind { return ticketevent.KindEvaluated }

func (r EvaluatedAppendRequest) RequestTicketID() string { return r.TicketID }

func (r EvaluatedAppendRequest) RequestJobID() string { return r.JobID }

func (r EvaluatedAppendRequest) RequestStatus() ticketevent.Status {
	if r.Status != "" {
		return r.Status
	}
	return ticketevent.StatusSucceeded
}

func (r EvaluatedAppendRequest) PayloadBytes() ([]byte, error) {
	if r.TicketID == "" {
		return nil, fmt.Errorf("evaluated append: ticket id required")
	}
	return json.Marshal(r.Payload)
}
