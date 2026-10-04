package send

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID       string
	ThreadID        string
	ClientMessageID string
	Content         string
	AttachmentIDs   []string
	ParentMessageID *string
	Model           string
	Stream          bool
}
