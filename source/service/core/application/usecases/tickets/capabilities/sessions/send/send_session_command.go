package send

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID string
	TicketID  string
	Content   string
	Model     string
	LeaseID   string
}
