package broadcast

import (
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/broadcastenvelope"
)

// CommentPinUpsert notifies ticket viewers that a preview comment pin (or one of
// its messages) was created, resolved, or deleted. Receivers refetch the pin
// list for the ticket; the envelope only carries identifiers.
type CommentPinUpsert struct {
	TicketID string
	PinID    string
}

var _ interfaces.BroadcastEnvelope = CommentPinUpsert{}

func (c CommentPinUpsert) Channels() []string {
	return []string{"ticket:" + c.TicketID}
}

func (c CommentPinUpsert) ID() string { return "" }

func (c CommentPinUpsert) Kind() string { return broadcastenvelope.KindCommentPinUpsert }

func (c CommentPinUpsert) Data() []byte {
	b, err := json.Marshal(map[string]string{
		"ticket_id": c.TicketID,
		"pin_id":    c.PinID,
	})
	if err != nil {
		return []byte(`{}`)
	}
	return b
}
