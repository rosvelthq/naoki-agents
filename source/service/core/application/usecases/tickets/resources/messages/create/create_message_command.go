package create

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID       string
	ThreadID        string
	ClientMessageID string
	Message         string
	AttachmentIDs   []string
	ParentMessageID *string
}
