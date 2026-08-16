package output

import (
	"context"

	"naokiagents/service/core/domain/billing"
)

// BillingPlanRepository reads the package catalog (bil_plans).
type BillingPlanRepository interface {
	ListPublicActive(ctx context.Context) ([]billing.Package, error)
	GetByID(ctx context.Context, id string) (*billing.Package, error)
	GetByCodeAndInterval(ctx context.Context, code string, interval billing.Interval) (*billing.Package, error)
	GetByPriceRID(ctx context.Context, priceRID string) (*billing.Package, error)
}
