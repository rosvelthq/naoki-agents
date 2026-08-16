package subscription

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

type UseCase struct {
	txMgr  output.TxManager
	events output.BillingWebhookEventRepository
	subs   interfaces.SubscriptionsService
}

func NewUseCase(txMgr output.TxManager, events output.BillingWebhookEventRepository, subs interfaces.SubscriptionsService) *UseCase {
	if txMgr == nil {
		panic("subscription: tx manager is required")
	}
	if events == nil {
		panic("subscription: webhook event repository is required")
	}
	if subs == nil {
		panic("subscription: subscriptions service is required")
	}
	return &UseCase{txMgr: txMgr, events: events, subs: subs}
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)
