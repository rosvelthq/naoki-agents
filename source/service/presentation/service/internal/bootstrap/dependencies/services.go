package dependencies

import (
	"naokiagents/service/core/application/interfaces"
	authprovision "naokiagents/service/core/application/services/authprovision"
	"naokiagents/service/core/application/services/dependencyanalyzer"
	organizationinvite "naokiagents/service/core/application/services/organizationinvite"
	organizationmembership "naokiagents/service/core/application/services/organizationmembership"
	declaredreqs "naokiagents/service/core/application/services/projects"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/ports/output"
)

type ServiceDeps struct {
	AuthProvision          authprovision.Service
	OrganizationMembership organizationmembership.Service
	OrganizationInvite     organizationinvite.Service
	TicketMove               ticketmove.TicketMoveService
	DependencyAnalyzer       dependencyanalyzer.Service
	DeclaredRequirements     declaredreqs.Service
	Broadcast                interfaces.BroadcastService
	JobDispatch              interfaces.JobDispatchService
	TicketEventAppend        interfaces.TicketEventAppendService
	Notifier                 output.OutboundNotifier
}
