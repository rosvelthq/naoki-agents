package subscriptions

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/billing"
)

func (s *Service) ApplyProviderState(ctx context.Context, state billing.ProviderSubscriptionState) error {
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

	if state.Deleted {
		free, err := s.loadFree(ctx)
		if err != nil {
			return err
		}
		seats, err := s.orgs.CountActiveMembers(ctx, state.OrganizationID)
		if err != nil {
			return fmt.Errorf("count active members: %w", err)
		}
		if seats < 1 {
			seats = 1
		}
		state.Status = billing.SubscriptionCanceled
		state.Seats = seats
		if err := s.subs.ApplyProviderState(ctx, state, *free); err != nil {
			return fmt.Errorf("apply deleted subscription: %w", err)
		}
		return nil
	}

	if state.Seats < 1 {
		return fmt.Errorf("%w: seats must be >= 1", billing.ErrInvalidSyncState)
	}
	if state.CurrentPeriodEnd.Before(state.CurrentPeriodStart) {
		return fmt.Errorf("%w: period is not ordered", billing.ErrInvalidSyncState)
	}
	if state.PriceRID == "" {
		return fmt.Errorf("%w: price_rid is required", billing.ErrInvalidSyncState)
	}
	pkg, err := s.plans.GetByPriceRID(ctx, state.PriceRID)
	if err != nil {
		return fmt.Errorf("load plan by price: %w", err)
	}
	if pkg == nil {
		return billing.ErrPlanNotFound
	}
	if err := s.subs.ApplyProviderState(ctx, state, *pkg); err != nil {
		return fmt.Errorf("apply provider state: %w", err)
	}
	return nil
}
