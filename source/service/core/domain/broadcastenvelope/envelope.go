// Package broadcastenvelope defines the wire shape of a realtime broadcast.
package broadcastenvelope

import "encoding/json"

const (
	KindTicketEvaluated = "TICKET_EVALUATED"
	KindTicketExecuted  = "TICKET_EXECUTED"
)

// Envelope is the JSON object sent as the Realtime broadcast body (Supabase "payload").
type Envelope struct {
	Channels []string        `json:"channels"`
	ID       string          `json:"id"`
	Kind     string          `json:"kind"`
	Data     json.RawMessage `json:"data"`
}
