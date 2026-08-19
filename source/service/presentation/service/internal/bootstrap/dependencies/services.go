package dependencies

import (
	"naokiagents/service/core/application/interfaces"
	authprovision "naokiagents/service/core/application/services/authprovision"
	"naokiagents/service/core/application/services/dependencyanalyzer"
	organizationinvite "naokiagents/service/core/application/services/organizationinvite"
	organizationmembership "naokiagents/service/core/application/services/organizationmembership"
	organizationprovision "naokiagents/service/core/application/services/organizationprovision"
	declaredreqs "naokiagents/service/core/application/services/projects"
	"naokiagents/service/core/application/services/promptresolver"
	ticketmove "naokiagents/service/core/application/services/ticketmove"
	"naokiagents/service/core/ports/output"
)

type ServiceDeps struct {
	AppvarsReload          interfaces.AppvarsReloadService
	AuthProvision          authprovision.Service
	OrganizationMembership organizationmembership.Service
	OrganizationProvision  organizationprovision.Service
	Subscriptions          interfaces.SubscriptionsService
	OrganizationInvite     organizationinvite.Service
	TicketMove             ticketmove.TicketMoveService
	DependencyAnalyzer     dependencyanalyzer.Service
	PromptResolver         promptresolver.Service
	DeclaredRequirements   declaredreqs.Service
	Broadcast              interfaces.BroadcastService
	JobDispatch            interfaces.JobDispatchService
	TicketEventAppend      interfaces.TicketEventAppendService
	Notifier               output.OutboundNotifier
	// ObjectStorage is nil when image storage is disabled (no Supabase secret key).
	ObjectStorage       interfaces.ObjectStorageService
	SupabaseIntegration interfaces.SupabaseIntegrationService
}
