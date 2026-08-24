package output

import (
	"context"

	"naokiagents/service/core/domain/billing"
)

// BillingSubscriptionRepository persists the one subscription row per organization.
// EnsureFree is idempotent and safe inside an existing transaction.
type BillingSubscriptionRepository interface {
	EnsureFree(ctx context.Context, organizationID, freePlanID string) (billing.Subscription, error)
	GetByOrganization(ctx context.Context, organizationID string) (*billing.Subscription, error)
	SetCustomerRID(ctx context.Context, organizationID, customerRID string) error
	// ClearCustomerRID drops a ghost/deleted Stripe customer id so checkout can recreate.
	ClearCustomerRID(ctx context.Context, organizationID string) error
	BindCheckout(ctx context.Context, state billing.CheckoutState) error
	ApplyProviderState(ctx context.Context, state billing.ProviderSubscriptionState, pkg billing.Package) error
	// UpdateSeats writes member-count quantity only. It must not touch synced_at;
	// subscription webhooks remain the Stripe event cursor.
	UpdateSeats(ctx context.Context, organizationID string, seats int64) error
	GetBySubscriptionRID(ctx context.Context, subscriptionRID string) (*billing.Subscription, error)
}
