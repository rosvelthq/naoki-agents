package thread

const (
	// MaxAttachmentsPerMessage is the per-message image cap (v1).
	MaxAttachmentsPerMessage = 4

	AttachmentPurposeContext = "context"
	AttachmentPurposeAsset     = "asset"
)

// MessageAttachment is a persisted link between a message and a stored image.
type MessageAttachment struct {
	ID             string
	OrganizationID string
	MessageID      string
	ObjectID       string
	ContentType    string
	Purpose        string
	Position       int
	SignedURL      string // populated on read; not stored
}
