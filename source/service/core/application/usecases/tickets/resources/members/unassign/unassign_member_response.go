package unassign

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	TicketID   string
	AccountIDs []string
}
