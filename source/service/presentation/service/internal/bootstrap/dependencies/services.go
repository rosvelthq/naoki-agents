package dependencies

import (
	"naokiagents/service/core/application/interfaces"
	organizationinvite "naokiagents/service/core/application/services/organizationinvite"
	declaredreqs "naokiagents/service/core/application/services/projects"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/ports/output"
)

type ServiceDeps struct {
	OrganizationInvite   organizationinvite.Service
	TicketMove           ticketmove.TicketMoveService
	DeclaredRequirements declaredreqs.Service
	Broadcast            interfaces.BroadcastService
	JobDispatch          interfaces.JobDispatchService
	Notifier             output.OutboundNotifier
}
