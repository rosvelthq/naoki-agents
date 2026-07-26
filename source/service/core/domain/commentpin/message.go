package commentpin

import "time"

// Message is a single reply within a comment pin thread.
type Message struct {
	ID        string
	PinID     string
	Text      string
	CreatedBy *string
	CreatedAt time.Time
}
