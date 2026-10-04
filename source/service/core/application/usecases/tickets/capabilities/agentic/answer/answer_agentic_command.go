package answer

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID  string
	ThreadID   string
	ToolCallID string
	Content    string
	Model      string
	Stream     bool
}
