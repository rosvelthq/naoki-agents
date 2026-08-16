package subscriptions

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/ports/output"
)

func (s *Service) SyncSeats(ctx context.Context, organizationID string) error {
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
	if effective.BillingMode != billing.BillingModePerSeat || sub.SubscriptionRID == "" {
		return nil
	}
	seats, err := s.orgs.CountActiveMembers(ctx, organizationID)
	if err != nil {
		return fmt.Errorf("count active members: %w", err)
	}
	if seats < 1 {
		seats = 1
	}
	if seats == sub.Seats {
		return nil
	}
		if err := s.provider.UpdateSubscriptionQuantity(ctx, sub.SubscriptionRID, seats); err != nil {
		return fmt.Errorf("%w: %w", output.ErrInfrastructure, err)
	}
	if err := s.subs.UpdateSeats(ctx, organizationID, seats); err != nil {
		return fmt.Errorf("update seats: %w", err)
	}
	return nil
}
