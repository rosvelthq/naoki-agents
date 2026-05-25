package ticket

import "time"

// ActorKind tags the origin of a Move.
type ActorKind string

const (
	ActorIdentity ActorKind = "IDENTITY"
	ActorAgent    ActorKind = "AGENT"
	ActorBot      ActorKind = "BOT"
)

// Actor identifies who triggered a Move.
type Actor struct {
	Kind ActorKind
	Name string
}

// Move is the input to TransitionService.MoveWithCascade. It captures
// the new (status, substatus, agentic) triple plus actor and reason.
type Move struct {
	Status    Status
	Substatus string
	Agentic   *Agentic
	Actor     Actor
	Reason    string
}

// MoveSnapshot captures the (status, substatus, agentic) triple at a
// given point in time.
type MoveSnapshot struct {
	Status    Status
	Substatus string
	Agentic   *Agentic
}

// TicketMoved is the domain event emitted when a ticket transitions.
// Replaces TicketStatusChanged for the new ledger.
type TicketMoved struct {
	TicketID        string
	TicketTrackerID string
	From            MoveSnapshot
	To              MoveSnapshot
	Actor           Actor
	Reason          string
	OccurredAt      time.Time
}

func agenticEq(a, b *Agentic) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return *a == *b
}
