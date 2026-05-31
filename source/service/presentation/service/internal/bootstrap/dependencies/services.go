package dependencies

import (
	"naokiagents/service/core/application/interfaces"
	declaredreqs "naokiagents/service/core/application/services/projects"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/ports/output"
)

type ServiceDeps struct {
	TicketMove           ticketmove.TicketMoveService
	DeclaredRequirements declaredreqs.Service
	Broadcast            interfaces.BroadcastService
	JobDispatch          interfaces.JobDispatchService
	Notifier             output.OutboundNotifier
}
