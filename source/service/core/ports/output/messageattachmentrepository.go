package output

import (
	"context"

	"naokiagents/service/core/domain/thread"
)

// MessageAttachmentRepository persists thr_message_attachments rows.
type MessageAttachmentRepository interface {
	Link(ctx context.Context, organizationID, messageID string, attachments []thread.MessageAttachment) error
	DeleteByMessageID(ctx context.Context, organizationID, messageID string) error
	ListByMessageIDs(ctx context.Context, messageIDs []string) (map[string][]thread.MessageAttachment, error)
	// ListLinkedObjectIDs returns which of the given object ids are already linked.
	ListLinkedObjectIDs(ctx context.Context, organizationID string, objectIDs []string) ([]string, error)
	UpdatePurpose(ctx context.Context, organizationID, objectID, purpose string) error
}
