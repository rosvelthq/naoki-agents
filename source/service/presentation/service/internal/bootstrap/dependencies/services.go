package dependencies

import (
	"naokiagents/service/core/application/interfaces"
	declaredreqs "naokiagents/service/core/application/services/projects"
	transitionticket "naokiagents/service/core/application/services/tickets"
	"naokiagents/service/core/ports/output"
)

type ServiceDeps struct {
	TicketTransition     transitionticket.Service
	DeclaredRequirements declaredreqs.Service
	Broadcast            interfaces.BroadcastService
	Notifier             output.OutboundNotifier
}
