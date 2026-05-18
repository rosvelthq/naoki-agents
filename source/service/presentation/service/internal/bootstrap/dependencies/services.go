package dependencies

import (
	declaredreqs "naokiagents/service/core/application/services/projects"
	transitionticket "naokiagents/service/core/application/services/tickets"
)

type ServiceDeps struct {
	TicketTransition     transitionticket.Service
	DeclaredRequirements declaredreqs.Service
}
