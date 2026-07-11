package transition

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID string
	TicketID  string
	Status    string
	Substatus *string
}
