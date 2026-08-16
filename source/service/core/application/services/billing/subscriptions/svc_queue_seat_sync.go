package subscriptions

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/library/jobenqueue"
	billingseatsync "naokiagents/service/core/application/library/jobenqueue/billingseatsync"
	"naokiagents/service/core/domain/billing"
)

func (s *Service) QueueSeatSync(ctx context.Context, organizationID string) error {
	if !s.enabled {
		return nil
	}
	if organizationID == "" {
		return fmt.Errorf("organization id is required")
	}
	sub, err := s.loadSubscription(ctx, organizationID)
	if err != nil {
		return err
	}
	free, err := s.loadFree(ctx)
	if err != nil {
		return err
	}
	effective := sub.EffectivePackage(*free)
	if effective.BillingMode != billing.BillingModePerSeat {
		return nil
	}
	if sub.SubscriptionRID == "" {
		return nil
	}
	_, err = s.dispatch.Enqueue(ctx, billingseatsync.JobRequest{
		JobConfiguration: jobenqueue.JobConfiguration{OrgID: organizationID},
	})
	if err != nil {
		return fmt.Errorf("enqueue seat sync: %w", err)
	}
	return nil
}
