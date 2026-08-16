package subscriptions

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/billing"
)

func (s *Service) ApplyCheckoutState(ctx context.Context, state billing.CheckoutState) error {
	if err := state.Validate(); err != nil {
		return err
	}
	sub, err := s.loadSubscription(ctx, state.OrganizationID)
	if err != nil {
		return err
	}
	if err := ridConflict(sub.CustomerRID, state.CustomerRID, billing.ErrCustomerConflict); err != nil {
		return err
	}
	if err := ridConflict(sub.SubscriptionRID, state.SubscriptionRID, billing.ErrSubscriptionConflict); err != nil {
		return err
	}
	if err := s.subs.BindCheckout(ctx, state); err != nil {
		return fmt.Errorf("bind checkout: %w", err)
	}
	return nil
}
