package fork

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID string
	TicketID  string
	ThreadID  string
	TurnID    string
}
