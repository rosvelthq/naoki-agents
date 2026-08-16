package get

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/input"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	subs output.BillingSubscriptionRepository
	org  input.CurrentOrganization
}

func NewUseCase(subs output.BillingSubscriptionRepository, org input.CurrentOrganization) *UseCase {
	if subs == nil {
		panic("get: billing subscription repository is required")
	}
	if org == nil {
		panic("get: current organization is required")
	}
	return &UseCase{subs: subs, org: org}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
