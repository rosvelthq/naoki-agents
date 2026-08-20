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
	// actor, and are eligible to link (prefix attachments/, not yet linked).
	ValidatePending(ctx context.Context, orgID, threadID, actorID string, objectIDs []string) ([]ValidatedAttachment, error)

	// LinkAfterMessage persists attachment rows for a created message.
	LinkAfterMessage(ctx context.Context, orgID, messageID string, validated []ValidatedAttachment) error

	// ListForMessages returns attachments with fresh signed URLs.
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
