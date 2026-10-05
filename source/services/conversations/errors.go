package conversations

import "errors"

var (
	// ErrNotFound: the thread or message does not exist in that organization.
	ErrNotFound = errors.New("conversations: not found")
	// ErrInvalid: a command failed validation. Wrapped errors say which field.
	ErrInvalid = errors.New("conversations: invalid command")
	// ErrLeaseBusy: another send holds the thread's lease.
	ErrLeaseBusy = errors.New("conversations: thread is busy")
	// ErrLeaseLost: the caller's lease expired or was taken over.
	ErrLeaseLost = errors.New("conversations: lease lost")
	// ErrRedacted: the provider-facing content was removed by retention. A
	// thread with redacted rows must be compacted before it is replayed.
	ErrRedacted = errors.New("conversations: content redacted")
	// ErrNotEditable: only a user's own, unanswered message can be edited or
	// deleted.
	ErrNotEditable = errors.New("conversations: message is not editable")
)
