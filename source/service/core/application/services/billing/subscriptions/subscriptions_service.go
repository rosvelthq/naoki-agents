package subscriptions

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/ports/output"
)

type Service struct {
	enabled         bool
	defaultPlanCode string
	plans           output.BillingPlanRepository
	subs            output.BillingSubscriptionRepository
	orgs            output.OrganizationRepository
	provider        output.BillingProvider
	dispatch        interfaces.JobDispatchService
}

var _ interfaces.SubscriptionsService = (*Service)(nil)

func NewService(
	enabled bool,
	defaultPlanCode string,
	plans output.BillingPlanRepository,
	subs output.BillingSubscriptionRepository,
	orgs output.OrganizationRepository,
	provider output.BillingProvider,
	dispatch interfaces.JobDispatchService,
) interfaces.SubscriptionsService {
	if defaultPlanCode == "" {
		panic("subscriptions: default plan code is required")
	}
	if plans == nil {
		panic("subscriptions: plan repository is required")
	}
	if subs == nil {
		panic("subscriptions: subscription repository is required")
	}
	if orgs == nil {
		panic("subscriptions: organization repository is required")
	}
	if provider == nil {
		panic("subscriptions: billing provider is required")
	}
	if dispatch == nil {
		panic("subscriptions: job dispatch is required")
	}
	return &Service{
		enabled:         enabled,
		defaultPlanCode: defaultPlanCode,
		plans:           plans,
		subs:            subs,
		orgs:            orgs,
		provider:        provider,
		dispatch:        dispatch,
	}
}

func (s *Service) loadSubscription(ctx context.Context, organizationID string) (*billing.Subscription, error) {
	sub, err := s.subs.GetByOrganization(ctx, organizationID)
	if err != nil {
		return nil, fmt.Errorf("load subscription: %w", err)
	}
	if sub == nil {
		return nil, billing.ErrSubscriptionMissing
	}
	return sub, nil
}

func (s *Service) loadFree(ctx context.Context) (*billing.Package, error) {
	free, err := s.plans.GetByCodeAndInterval(ctx, s.defaultPlanCode, billing.IntervalMonth)
	if err != nil {
		return nil, fmt.Errorf("load default plan: %w", err)
	}
	if free == nil {
		return nil, billing.ErrPlanNotFound
	}
	return free, nil
}

func ridConflict(local, incoming string, sentinel error) error {
	if local != "" && local != incoming {
		return sentinel
	}
	return nil
}
