package library

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/library/ticketthreads"
	"naokiagents/service/core/domain/ticket"
	"naokiagents/service/core/ports/output"
)

// EnsureSession makes any ticket usable as a session, provisioning lazily so a
// session is no longer exclusive to session-origin (INTERACTIVE) tickets: it
// guarantees a CHAT thread and a SessionState row exist and returns the ticket
// plus its state. Idempotent — a session-origin ticket (already seeded at
// creation) passes straight through.
//
// It never mutates membership: callers that represent participation (send /
// answer) add the member themselves; read paths (get) leave it untouched so
// merely opening the preview does not assign the viewer to the ticket.
func EnsureSession(
	ctx context.Context,
	tickets output.TicketRepository,
	sessionState output.SessionStateRepository,
	ticketID string,
) (*ticket.Ticket, *ticket.SessionState, error) {
	tk, err := tickets.GetByID(ctx, ticketID)
	if err != nil {
		return nil, nil, fmt.Errorf("get ticket: %w", err)
	}
	if tk == nil {
		return nil, nil, fmt.Errorf("%w: %s", ticket.ErrNotFound, ticketID)
	}
	if ticket.IsSessionTerminal(tk.Status) {
		return nil, nil, fmt.Errorf("%w: session is closed", ticket.ErrInvalidSession)
	}

	chat, err := ticketthreads.FindOrCreateChat(ctx, tickets, ticketID)
	if err != nil {
		return nil, nil, fmt.Errorf("ensure chat thread: %w", err)
	}
	if err := sessionState.Ensure(ctx, ticketID, chat.ID); err != nil {
		return nil, nil, fmt.Errorf("ensure session state: %w", err)
	}

	state, err := sessionState.GetByTicketID(ctx, ticketID)
	if err != nil {
		return nil, nil, fmt.Errorf("get session state: %w", err)
	}
	if state == nil || state.ChatThreadID == nil || *state.ChatThreadID == "" {
		return nil, nil, fmt.Errorf("%w: session state missing", ticket.ErrInvalidSession)
	}
	return tk, state, nil
}
