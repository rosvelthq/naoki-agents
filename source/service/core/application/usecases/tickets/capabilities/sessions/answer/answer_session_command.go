package answer

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID  string
	TicketID   string
	ToolCallID string // optional; defaults to newest pending ask
	Content    string
	Model      string
	LeaseID    string
	MessageID  string
}
