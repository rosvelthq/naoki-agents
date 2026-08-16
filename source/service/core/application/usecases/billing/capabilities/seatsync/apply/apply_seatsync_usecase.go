package apply

import (
	"naokiagents/service/core/application/interfaces"
)

type UseCase struct {
	subs interfaces.SubscriptionsService
}

func NewUseCase(subs interfaces.SubscriptionsService) *UseCase {
	if subs == nil {
		panic("apply: subscriptions service is required")
	}
	return &UseCase{subs: subs}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
