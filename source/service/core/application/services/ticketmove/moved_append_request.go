package ticketmove

import (
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	movedpayload "naokiagents/service/core/application/library/ticketeventappend/moved"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/domain/ticketevent"
)

// movedAppendRequest records one status change in the ticket's Activity.
type movedAppendRequest struct {
	move ticket.TicketMoved
}

var _ interfaces.TicketEventAppendRequest = movedAppendRequest{}

func (movedAppendRequest) Kind() ticketevent.Kind            { return ticketevent.KindMoved }
func (movedAppendRequest) RequestJobID() string              { return "" }
func (r movedAppendRequest) RequestTicketID() string         { return r.move.TicketID }
func (movedAppendRequest) RequestStatus() ticketevent.Status { return ticketevent.StatusInfo }

func (r movedAppendRequest) PayloadBytes() ([]byte, error) {
	if r.move.TicketID == "" {
		return nil, fmt.Errorf("moved append: ticket id required")
	}
	from := movedpayload.Snapshot{Status: string(r.move.From.Status), Substatus: r.move.From.Substatus}
	to := movedpayload.Snapshot{Status: string(r.move.To.Status), Substatus: r.move.To.Substatus}
	return json.Marshal(movedpayload.Payload{
		From:       from,
		To:         to,
		ActorKind:  string(r.move.Actor.Kind),
		ActorName:  r.move.Actor.Name,
		Reason:     r.move.Reason,
		DisplayMsg: movedpayload.DisplayMessage(from, to),
	})
}

// statusChanged: agentic-only moves (queued, re-evaluating) are pipeline
// bookkeeping, not a change anyone made to the ticket's status.
func statusChanged(m ticket.TicketMoved) bool {
	return m.From.Status != m.To.Status || m.From.Substatus != m.To.Substatus
}
