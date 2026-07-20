package ticket

import (
	"errors"
	"fmt"

	"naokiagents/service/core/domain/thread"
)

var ErrNotFound = errors.New("ticket not found")

var (
	ErrParentMessageNotFound   = thread.ErrParentMessageNotFound
	ErrNestedReply             = thread.ErrNestedReply
	ErrParentThreadMismatch    = thread.ErrParentThreadMismatch
	ErrRepliesNotAllowed       = thread.ErrRepliesNotAllowed
	ErrAssistantThreadEndpoint = thread.ErrAssistantThreadEndpoint
	ErrHumanMessageNotAllowed  = thread.ErrHumanMessageNotAllowed
	ErrSystemThreadHTTPCreate  = thread.ErrSystemThreadHTTPCreate
	ErrDuplicateSystemThread   = thread.ErrDuplicateSystemThread
)

// ErrPipelineNotAllowed indicates a standard pipeline operation was attempted
// on an interactive session ticket.
var ErrPipelineNotAllowed = errors.New("interactive session tickets cannot use the standard ticket pipeline")

// ErrAssigneeNotProjectMember indicates an account cannot be assigned to a
// ticket because it is not a member of the ticket's project.
var ErrAssigneeNotProjectMember = errors.New("account is not a member of the ticket's project")

// InvalidTransitionError indicates a disallowed status transition.
type InvalidTransitionError struct {
	From Status
	To   Status
}

func (e InvalidTransitionError) Error() string {
	return fmt.Sprintf("invalid transition from %q to %q", e.From, e.To)
}

// AgenticNotAllowedError indicates an Agentic value is not allowed for a status.
type AgenticNotAllowedError struct {
	Agentic Agentic
	Status  Status
}

func (e AgenticNotAllowedError) Error() string {
	return fmt.Sprintf("agentic %q not allowed in status %q", e.Agentic, e.Status)
}
