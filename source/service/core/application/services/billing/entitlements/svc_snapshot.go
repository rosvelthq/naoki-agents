package entitlements

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/billing"
	"naokiagents/service/core/ports/output"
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
	start, end := previewPeriod(time.Now().UTC(), sub)
	preview, err := s.previewUsage.PreviewUsage(ctx, organizationID, "", start, end)
	if err != nil {
		return interfaces.EntitlementsSnapshot{}, fmt.Errorf("preview usage: %w", err)
	}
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
		if current, ok := previewCurrent(feature, preview); ok {
			ev.Current = &current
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

// previewCurrent reports preview usage in plan units: vCPU, MiB, vCPU-hours.
func previewCurrent(feature billing.Feature, u output.EnvironmentUsage) (int64, bool) {
	switch feature {
	case billing.FeaturePreviewConcurrentVCPU:
		return u.ConcurrentCPUMillis / 1000, true
	case billing.FeaturePreviewConcurrentMemoryMiB:
		return u.ConcurrentMemoryMiB, true
	case billing.FeaturePreviewVCPUHoursMonth:
		return int64(u.VCPUSeconds / 3600), true
	}
	return 0, false
}

// previewPeriod mirrors previewlimits.Period (services cannot import each other).
func previewPeriod(now time.Time, sub billing.Subscription) (time.Time, time.Time) {
	if sub.CurrentPeriodStart != nil && sub.CurrentPeriodEnd != nil && now.Before(*sub.CurrentPeriodEnd) {
		return *sub.CurrentPeriodStart, *sub.CurrentPeriodEnd
	}
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	return start, start.AddDate(0, 1, 0)
}
