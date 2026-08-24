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

	snap, err := s.provider.GetSubscription(ctx, state.SubscriptionRID)
	if err != nil {
		return fmt.Errorf("retrieve subscription after checkout: %w", err)
	}
	if snap.OrganizationID != "" && snap.OrganizationID != state.OrganizationID {
		return fmt.Errorf("%w: subscription organization_id mismatch", billing.ErrInvalidSyncState)
	}
	if snap.CustomerRID != "" && snap.CustomerRID != state.CustomerRID {
		return billing.ErrCustomerConflict
	}
	if snap.SubscriptionRID != "" && snap.SubscriptionRID != state.SubscriptionRID {
		return billing.ErrSubscriptionConflict
	}
	status, err := billing.ParseSubscriptionStatus(snap.Status)
	if err != nil {
		return err
	}

	if err := s.subs.BindCheckout(ctx, state); err != nil {
		return fmt.Errorf("bind checkout: %w", err)
	}
	return s.ApplyProviderState(ctx, billing.ProviderSubscriptionState{
		EventRID:           state.EventRID,
		OccurredAt:         state.OccurredAt,
		OrganizationID:     state.OrganizationID,
		CustomerRID:        state.CustomerRID,
		SubscriptionRID:    state.SubscriptionRID,
		PriceRID:           snap.PriceRID,
		Status:             status,
		Seats:              snap.Seats,
		CurrentPeriodStart: snap.CurrentPeriodStart,
		CurrentPeriodEnd:   snap.CurrentPeriodEnd,
		CancelAtPeriodEnd:  snap.CancelAtPeriodEnd,
	})
}
