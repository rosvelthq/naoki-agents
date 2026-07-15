package ticket

import (
	"errors"
	"fmt"
)

var ErrNotFound = errors.New("ticket not found")

// ErrParentMessageNotFound indicates a reply referenced a missing parent message.
var ErrParentMessageNotFound = errors.New("parent message not found")

// ErrNestedReply indicates a reply targeted a message that is itself a reply
// (only one level of nesting is allowed).
var ErrNestedReply = errors.New("replies cannot have replies")

// ErrParentThreadMismatch indicates a reply's parent belongs to a different thread.
var ErrParentThreadMismatch = errors.New("parent message belongs to a different thread")

// ErrPipelineNotAllowed indicates a standard pipeline operation was attempted
// on an interactive session ticket.
var ErrPipelineNotAllowed = errors.New("interactive session tickets cannot use the standard ticket pipeline")

// ErrAssigneeNotProjectMember indicates an account cannot be assigned to a
// ticket because it is not a member of the ticket's project.
var ErrAssigneeNotProjectMember = errors.New("account is not a member of the ticket's project")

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

