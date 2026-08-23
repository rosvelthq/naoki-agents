package interfaces

import (
	"context"
	"time"

	"naokiagents/service/core/domain/thread"
	"naokiagents/service/core/ports/output"
)

// MessageAttachmentsService validates pending uploads and links them to
// messages, and builds LLM-ready content from stored attachments.
type MessageAttachmentsService interface {
	// ValidatePending checks object ids belong to the org, were uploaded by the
	// actor, live under attachments/{threadID}/, and are not yet linked.
	ValidatePending(ctx context.Context, orgID, threadID, actorID string, objectIDs []string) ([]ValidatedAttachment, error)

	// LinkAfterMessage persists attachment rows for a created message.
	LinkAfterMessage(ctx context.Context, orgID, messageID string, validated []ValidatedAttachment) error

	// ReplaceLinked clears existing links for the message, validates pending uploads,
	// and links the new set (pending inbound edit).
	ReplaceLinked(ctx context.Context, orgID, threadID, actorID, messageID string, objectIDs []string) error

	// CreateLinked runs create then LinkAfterMessage in one DB transaction when
	// validated is non-empty (requires a TxManager on the service).
	CreateLinked(ctx context.Context, orgID string, validated []ValidatedAttachment, create func(context.Context) (messageID string, err error)) (messageID string, err error)

	// ListForMessages returns attachments with fresh signed URLs and content types.
	ListForMessages(ctx context.Context, messageIDs []string) (map[string][]thread.MessageAttachment, error)

	// ApplyToUserMessage mutates msg for LLM history: vision parts or placeholder.
	ApplyToUserMessage(ctx context.Context, msg *output.LLMMessage, attachments []thread.MessageAttachment, model string) error
}

// ValidatedAttachment is a pending upload cleared for linking.
type ValidatedAttachment struct {
	ObjectID    string
	ContentType string
	Purpose     string
	Position    int
}

// LLMCapabilitiesService exposes model capability lookups from the appvars catalog.
type LLMCapabilitiesService interface {
	SupportsVision(model string, at time.Time) bool
}
