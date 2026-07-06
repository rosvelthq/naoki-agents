package interfaces

import (
	"context"

	"naokiagents/service/core/domain/ticketevent"
)

// TicketEventAppendService appends ticket events. Implement TicketEventAppendRequest
// next to the single caller that emits each kind (apply or notifier).
//
// Append is sequential; failure on request N leaves 1..N-1 persisted.
type TicketEventAppendService interface {
	Append(ctx context.Context, requests ...TicketEventAppendRequest) ([]string, error)
}

type TicketEventAppendRequest interface {
	Kind() ticketevent.Kind
	RequestTicketID() string
	RequestJobID() string
	RequestStatus() ticketevent.Status
	PayloadBytes() ([]byte, error)
}
