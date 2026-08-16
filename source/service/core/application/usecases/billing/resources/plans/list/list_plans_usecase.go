package list

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	plans output.BillingPlanRepository
}

func NewUseCase(plans output.BillingPlanRepository) *UseCase {
	if plans == nil {
		panic("list: billing plan repository is required")
	}
	return &UseCase{plans: plans}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
