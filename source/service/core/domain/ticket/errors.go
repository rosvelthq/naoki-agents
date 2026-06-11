package ticket

import (
	"errors"
	"fmt"
)

var ErrNotFound = errors.New("ticket not found")

// InvalidTransitionError indicates a disallowed status transition.
// It is returned by Status.ValidateTransition so callers can classify
// validation failures without parsing strings.
type InvalidTransitionError struct {
	From Status
	To   Status
}

func (e InvalidTransitionError) Error() string {
	return fmt.Sprintf("invalid transition from %q to %q", e.From, e.To)
}

// AgenticNotAllowedError indicates an Agentic value is not allowed for a status.
// It is returned by Ticket.ApplyMove so callers can classify validation failures
// without parsing strings.
type AgenticNotAllowedError struct {
	Agentic Agentic
	Status  Status
}

func (e AgenticNotAllowedError) Error() string {
	return fmt.Sprintf("agentic %q not allowed in status %q", e.Agentic, e.Status)
}

