package entitlements

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/billing"
)

func (s *Service) Snapshot(ctx context.Context, organizationID string) (interfaces.EntitlementsSnapshot, error) {
	if organizationID == "" {
		return interfaces.EntitlementsSnapshot{}, fmt.Errorf("%w: organization id is required", billing.ErrInvalidEntitlement)
	}
	sub, pkg, err := s.resolveEffective(ctx, organizationID)
	if err != nil {
		return interfaces.EntitlementsSnapshot{}, err
	}
	overrides, err := s.overrides.ListByOrganization(ctx, organizationID)
	if err != nil {
		return interfaces.EntitlementsSnapshot{}, fmt.Errorf("list entitlement overrides: %w", err)
	}
	limits, err := pkg.Limits.Merge(overrides)
	if err != nil {
		return interfaces.EntitlementsSnapshot{}, err
	}
	values := map[billing.Feature]interfaces.EntitlementValue{}
	for _, feature := range billing.AllFeatures() {
		limit, err := limits.For(feature)
		if err != nil {
			return interfaces.EntitlementsSnapshot{}, err
		}
		ev := interfaces.EntitlementValue{Limit: limit}
		if feature == billing.FeatureThreadsPerTicket {
			values[feature] = ev
			continue
		}
		current, err := s.count(ctx, organizationID, feature, "")
		if err != nil {
			return interfaces.EntitlementsSnapshot{}, err
		}
		ev.Current = &current
		values[feature] = ev
	}
	return interfaces.EntitlementsSnapshot{Package: pkg, Subscription: sub, Values: values}, nil
}
