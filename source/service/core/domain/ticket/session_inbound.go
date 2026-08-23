package ticket

import "time"

// SessionInboundDelivery controls when a mid-turn user message enters the agent loop.
type SessionInboundDelivery string

const (
	SessionInboundNextIteration SessionInboundDelivery = "next_iteration"
	SessionInboundAfterTurn     SessionInboundDelivery = "after_turn"
)

// SessionInboundStatus is the queue row lifecycle.
type SessionInboundStatus string

const (
	SessionInboundPending   SessionInboundStatus = "pending"
	SessionInboundConsumed  SessionInboundStatus = "consumed"
	SessionInboundCancelled SessionInboundStatus = "cancelled"
)

// SessionInbound is one queued user message for an interactive session turn.
type SessionInbound struct {
	ID             string
	OrganizationID string
	TicketID       string
	AccountID      string
	Delivery       SessionInboundDelivery
	Content        string
	Model          *string
	AttachmentIDs  []string
	MessageID      *string
	Status         SessionInboundStatus
	CreatedAt      time.Time
	ConsumedAt     *time.Time
}

// SessionInboundEnqueue is the insert shape for a mid-turn message.
type SessionInboundEnqueue struct {
	TicketID      string
	AccountID     string
	Delivery      SessionInboundDelivery
	Content       string
	Model         string
	AttachmentIDs []string
	MessageID     string
}
