package library

import (
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	execpayload "naokiagents/service/core/application/library/ticketeventappend/executed"
	"naokiagents/service/core/domain/ticketevent"
)

type ExecutedAppendRequest struct {
	TicketID string
	Status   ticketevent.Status
	JobID    string
	Payload  execpayload.Payload
}

var _ interfaces.TicketEventAppendRequest = ExecutedAppendRequest{}

func (ExecutedAppendRequest) Kind() ticketevent.Kind { return ticketevent.KindExecuted }

func (r ExecutedAppendRequest) RequestTicketID() string { return r.TicketID }

func (r ExecutedAppendRequest) RequestJobID() string { return r.JobID }

func (r ExecutedAppendRequest) RequestStatus() ticketevent.Status {
	if r.Status != "" {
		return r.Status
	}
	return ticketevent.StatusSucceeded
}

func (r ExecutedAppendRequest) PayloadBytes() ([]byte, error) {
	if r.TicketID == "" {
		return nil, fmt.Errorf("executed append: ticket id required")
	}
	return json.Marshal(r.Payload)
}
