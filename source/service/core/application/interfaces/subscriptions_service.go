package interfaces

import (
	"context"

	"naokiagents/service/core/domain/billing"
)

// SubscriptionsService keeps the local organization subscription convergent.
type SubscriptionsService interface {
	EnsureForOrganization(ctx context.Context, organizationID string) (billing.Subscription, error)
	ApplyCheckoutState(ctx context.Context, state billing.CheckoutState) error
	ApplyProviderState(ctx context.Context, state billing.ProviderSubscriptionState) error
	QueueSeatSync(ctx context.Context, organizationID string) error
	SyncSeats(ctx context.Context, organizationID string) error
}
