package start

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	org          input.CurrentOrganization
	orgs         output.OrganizationRepository
	plans        output.BillingPlanRepository
	subs         output.BillingSubscriptionRepository
	provider     output.BillingProvider
	successURL   string
	cancelURL    string
}

func NewUseCase(
	org input.CurrentOrganization,
	orgs output.OrganizationRepository,
	plans output.BillingPlanRepository,
	subs output.BillingSubscriptionRepository,
	provider output.BillingProvider,
	checkoutSuccessURL string,
	checkoutCancelURL string,
) *UseCase {
	if org == nil {
		panic("start: current organization is required")
	}
	if orgs == nil {
		panic("start: organization repository is required")
	}
	if plans == nil {
		panic("start: billing plan repository is required")
	}
	if subs == nil {
		panic("start: billing subscription repository is required")
	}
	if provider == nil {
		panic("start: billing provider is required")
	}
	return &UseCase{
		org: org, orgs: orgs, plans: plans, subs: subs, provider: provider,
		successURL: checkoutSuccessURL, cancelURL: checkoutCancelURL,
	}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
