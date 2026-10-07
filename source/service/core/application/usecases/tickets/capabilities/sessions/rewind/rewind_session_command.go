package rewind

import "naokiagents/service/core/application/interfaces"

// Command undoes a session back to before one of the caller's messages
// ("undo to here", forks S2).
type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID string
	TicketID  string
	// ThreadID is the thread the request names. It must be the session's
	// current chat: older versions of the conversation are read-only.
	ThreadID string
	// MessageID is the user message to undo, with everything after it.
	MessageID string
}
