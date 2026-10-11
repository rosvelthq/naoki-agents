package entitlements

import (
	"context"
	"fmt"

	"naokiagents/service/core/domain/billing"
)

func (s *Service) CheckWithinQuota(ctx context.Context, organizationID string) error {
	if organizationID == "" {
		return fmt.Errorf("%w: organization id is required", billing.ErrInvalidEntitlement)
	}
	snap, err := s.Snapshot(ctx, organizationID)
	if err != nil {
		return err
	}
	for _, feature := range billing.AllFeatures() {
		if feature == billing.FeatureThreadsPerTicket || feature.IsPreviewResource() {
			continue
		}
		ev, ok := snap.Values[feature]
		if !ok {
			return fmt.Errorf("%w: missing snapshot value for %q", billing.ErrInvalidEntitlement, feature)
		}
		if ev.Limit.Unlimited {
			continue
		}
		var current int64
		if ev.Current != nil {
			current = *ev.Current
		}
		if !ev.Limit.Allows(current, 0) {
			return billing.LimitReached(feature, ev.Limit.Value, current)
		}
	}
	return nil
}
