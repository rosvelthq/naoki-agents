package thread

import "errors"

var (
	ErrParentMessageNotFound   = errors.New("parent message not found")
	ErrNestedReply             = errors.New("replies cannot have replies")
	ErrParentThreadMismatch    = errors.New("parent message belongs to a different thread")
	ErrRepliesNotAllowed       = errors.New("replies are only allowed on DISCUSSION or SYSTEM threads")
	ErrAssistantThreadEndpoint = errors.New("assistant threads use /v1/assistant/threads")
	// ErrHumanMessageNotAllowed is returned when a human POST targets a non-DISCUSSION thread.
	ErrHumanMessageNotAllowed = errors.New("human messages are only allowed on DISCUSSION threads")
	// ErrSystemThreadHTTPCreate is returned when HTTP tries to create a SYSTEM thread (D-THR-10).
	ErrSystemThreadHTTPCreate = errors.New("SYSTEM threads are created with the ticket; use FindOrCreate")
	// ErrDuplicateSystemThread is returned when a second SYSTEM thread is attached to a ticket.
	ErrDuplicateSystemThread = errors.New("ticket already has a SYSTEM thread")
)
