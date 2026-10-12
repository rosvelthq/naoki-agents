package rewind

import (
	"errors"

	"naokiagents/service/core/application/interfaces"
)

var (
	// ErrTurnNotFinished means the requested turn belongs to the session's
	// current lineage but has no turn_ended event in it.
	ErrTurnNotFinished = errors.New("turn is not finished")
	// ErrTurnNotInLineage means the turn exists in the organization but is not
	// part of the requested thread's fork lineage.
	ErrTurnNotInLineage = errors.New("turn is not part of this thread lineage")
)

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

// RestoreCommand restores a session to immediately after a finished turn.
type RestoreCommand struct {
	interfaces.UseCaseBaseCommand
	AccountID string
	TicketID  string
	// ThreadID must be the session's current chat.
	ThreadID string
	// TurnID names the opening row shared by the turn's rows.
	TurnID string
}
