package ticket

import (
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	pingpayload "naokiagents/service/core/application/library/ticketeventappend/outboundping"
	"naokiagents/service/core/domain/outbound"
	"naokiagents/service/core/domain/ticketevent"
)

type OutboundPingAppendRequest struct {
	TicketID string
	Status   ticketevent.Status
	Template outbound.Template
	Channel  string
	Note     string
}

var _ interfaces.TicketEventAppendRequest = OutboundPingAppendRequest{}

func (OutboundPingAppendRequest) Kind() ticketevent.Kind { return ticketevent.KindOutboundPing }

func (OutboundPingAppendRequest) RequestJobID() string { return "" }

func (r OutboundPingAppendRequest) RequestTicketID() string { return r.TicketID }

func (r OutboundPingAppendRequest) RequestStatus() ticketevent.Status {
	if r.Status != "" {
		return r.Status
	}
	return ticketevent.StatusInfo
}

func (r OutboundPingAppendRequest) PayloadBytes() ([]byte, error) {
	if r.TicketID == "" {
		return nil, fmt.Errorf("outboundping append: ticket id required")
	}
	status := outboundStatusFromEvent(r.RequestStatus())
	return json.Marshal(pingpayload.Payload{
		Template: string(r.Template),
		Channel:  r.Channel,
		Status:   status,
		Note:     strings.TrimSpace(r.Note),
	})
}

func outboundStatusFromEvent(s ticketevent.Status) string {
	switch s {
	case ticketevent.StatusSucceeded:
		return "succeeded"
	case ticketevent.StatusFailed:
		return "failed"
	default:
		return "info"
	}
}
