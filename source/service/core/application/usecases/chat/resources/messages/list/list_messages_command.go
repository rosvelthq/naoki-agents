package list

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID      string
	ConversationID string
	Cursor         int64
	Limit          int
}
