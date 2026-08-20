package output

import (
	"context"

	"naokiagents/service/core/domain/thread"
)

// MessageAttachmentRepository persists thr_message_attachments rows.
type MessageAttachmentRepository interface {
	Link(ctx context.Context, organizationID, messageID string, attachments []thread.MessageAttachment) error
	ListByMessageIDs(ctx context.Context, messageIDs []string) (map[string][]thread.MessageAttachment, error)
	UpdatePurpose(ctx context.Context, organizationID, objectID, purpose string) error
}
