package subscriptions

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/billing"
)

func (s *Service) EnsureForOrganization(ctx context.Context, organizationID string) (billing.Subscription, error) {
	if organizationID == "" {
		return billing.Subscription{}, fmt.Errorf("organization id is required")
	}
	free, err := s.plans.GetByCodeAndInterval(ctx, s.defaultPlanCode, billing.IntervalMonth)
	if err != nil {
		return billing.Subscription{}, fmt.Errorf("load default plan: %w", err)
	}
	if free == nil {
		return billing.Subscription{}, billing.ErrPlanNotFound
	}
	sub, err := s.subs.EnsureFree(ctx, organizationID, free.ID)
	if err != nil {
		return billing.Subscription{}, fmt.Errorf("ensure free subscription: %w", err)
	}
	return sub, nil
}
