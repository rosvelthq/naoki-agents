package composition

import (
	"naokiagents/service/core/application/interfaces"
	entitlements "naokiagents/service/core/application/services/billing/entitlements"
	startcheckout "naokiagents/service/core/application/usecases/billing/capabilities/checkout/start"
	startportal "naokiagents/service/core/application/usecases/billing/capabilities/portal/start"
	getentitlement "naokiagents/service/core/application/usecases/billing/resources/entitlements/get"
	getsubscription "naokiagents/service/core/application/usecases/billing/resources/subscriptions/get"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
	"naokiagents/service/infrastructure/di"
)

func registerBillingUseCases(app *App, deps RegisterDeps) {
	AddScoped(app, func(r di.Resolver) (interfaces.EntitlementsService, error) {
		return entitlements.NewService(
			deps.BillingEnabled,
			deps.BillingDefaultPlanCode,
			deps.Platform.BillingPlan,
			deps.Platform.BillingSubscription,
			deps.Platform.BillingOverride,
			deps.Platform.Organization,
			di.MustGet[output.ProjectRepository](r),
			di.MustGet[output.VCSRepositoryLinkRepository](r),
			di.MustGet[output.TicketRepository](r),
			deps.Platform.Thread,
			di.MustGet[output.MCPServerRepository](r),
			deps.Platform.LLMOrgCredential,
			deps.Platform.EnvironmentUsage,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*getentitlement.UseCase, error) {
		return getentitlement.NewUseCase(
			di.MustGet[interfaces.EntitlementsService](r),
			di.MustGet[input.CurrentOrganization](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*getsubscription.UseCase, error) {
		return getsubscription.NewUseCase(
			deps.Platform.BillingSubscription,
			di.MustGet[input.CurrentOrganization](r),
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*startcheckout.UseCase, error) {
		return startcheckout.NewUseCase(
			di.MustGet[input.CurrentOrganization](r),
			deps.Platform.Organization,
			deps.Platform.BillingPlan,
			deps.Platform.BillingSubscription,
			deps.BillingProvider,
			deps.CheckoutSuccessURL,
			deps.CheckoutCancelURL,
		), nil
	})
	AddScoped(app, func(r di.Resolver) (*startportal.UseCase, error) {
		return startportal.NewUseCase(
			di.MustGet[input.CurrentOrganization](r),
			deps.Platform.BillingSubscription,
			deps.BillingProvider,
			deps.PortalReturnURL,
		), nil
	})
}
