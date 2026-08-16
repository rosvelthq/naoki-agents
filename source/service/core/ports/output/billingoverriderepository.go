package output

import (
	"context"

	"naokiagents/service/core/domain/billing"
)

// BillingEntitlementOverrideRepository lists org-specific limit replacements.
type BillingEntitlementOverrideRepository interface {
	ListByOrganization(ctx context.Context, organizationID string) (map[billing.Feature]billing.Limit, error)
}
