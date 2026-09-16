package publishticket

import "naokiagents/service/core/application/interfaces"

type Response struct {
	interfaces.UseCaseBaseResponse
	TicketID               string
	MergedPRs              []int
	MovedToDone            bool
	EnqueuedActionRunJobID string
}
