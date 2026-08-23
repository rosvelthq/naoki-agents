package interfaces

import "context"

// TurngateService tracks the in-process cancel handle for an interactive session turn.
// Interrupt only cancels turns registered on this API process (v1).
type TurngateService interface {
	// Begin registers a cancelable child context for ticketID. end must be called when the turn exits.
	Begin(parent context.Context, ticketID string) (ctx context.Context, end func())
	// Interrupt cancels the active turn for ticketID. Returns false when no turn is registered here.
	Interrupt(ticketID string) bool
	// Active reports whether this process holds a turn for ticketID.
	Active(ticketID string) bool
}
