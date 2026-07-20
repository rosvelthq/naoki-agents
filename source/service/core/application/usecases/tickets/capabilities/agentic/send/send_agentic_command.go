package send

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID string
	ThreadID  string
	Content   string
	// ParentMessageID posts the mention inside an existing subthread
	// (optional; same one-level rule as message create).
	ParentMessageID *string
	Model           string
	Stream          bool
}
