package billing

import (
	checkoutwebhook "naokiagents/service/core/application/usecases/billing/capabilities/webhooks/checkout"
	subscriptionwebhook "naokiagents/service/core/application/usecases/billing/capabilities/webhooks/subscription"
	listplans "naokiagents/service/core/application/usecases/billing/resources/plans/list"
)

type Handler struct {
	listPlans             *listplans.UseCase
	checkoutWebhook       *checkoutwebhook.UseCase
	subscriptionWebhook   *subscriptionwebhook.UseCase
	stripeWebhookSecret   string
}

func NewHandler(
	listPlans *listplans.UseCase,
	checkoutWebhook *checkoutwebhook.UseCase,
	subscriptionWebhook *subscriptionwebhook.UseCase,
	stripeWebhookSecret string,
) *Handler {
	return &Handler{
		listPlans:           listPlans,
		checkoutWebhook:     checkoutWebhook,
		subscriptionWebhook: subscriptionWebhook,
		stripeWebhookSecret: stripeWebhookSecret,
	}
}
