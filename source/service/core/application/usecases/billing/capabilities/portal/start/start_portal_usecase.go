package start

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	org       input.CurrentOrganization
	subs      output.BillingSubscriptionRepository
	provider  output.BillingProvider
	returnURL string
}

func NewUseCase(org input.CurrentOrganization, subs output.BillingSubscriptionRepository, provider output.BillingProvider, portalReturnURL string) *UseCase {
	if org == nil {
		panic("start: current organization is required")
	}
	if subs == nil {
		panic("start: billing subscription repository is required")
	}
	if provider == nil {
		panic("start: billing provider is required")
	}
	return &UseCase{org: org, subs: subs, provider: provider, returnURL: portalReturnURL}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
