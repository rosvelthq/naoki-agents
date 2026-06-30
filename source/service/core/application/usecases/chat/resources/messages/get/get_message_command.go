package get

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID      string
	ConversationID string
	MessageID      string
}
