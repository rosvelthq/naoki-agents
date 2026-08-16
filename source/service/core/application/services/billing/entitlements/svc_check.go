package entitlements

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/billing"
)

func (s *Service) Check(ctx context.Context, check interfaces.EntitlementCheck) error {
	if check.OrganizationID == "" {
		return fmt.Errorf("%w: organization id is required", billing.ErrInvalidEntitlement)
	}
	if !check.Feature.IsValid() {
		return fmt.Errorf("%w: unknown feature %q", billing.ErrInvalidEntitlement, check.Feature)
	}
	if check.Requested < 0 {
		return fmt.Errorf("%w: requested must be non-negative", billing.ErrInvalidEntitlement)
	}
	if check.Feature == billing.FeatureThreadsPerTicket {
		if check.SubjectID == "" {
			return fmt.Errorf("%w: ticket id is required for threads_per_ticket", billing.ErrInvalidEntitlement)
		}
	} else if check.SubjectID != "" {
		return fmt.Errorf("%w: subject id is only valid for threads_per_ticket", billing.ErrInvalidEntitlement)
	}

	_, pkg, err := s.resolveEffective(ctx, check.OrganizationID)
	if err != nil {
		return err
	}
	overrides, err := s.overrides.ListByOrganization(ctx, check.OrganizationID)
	if err != nil {
		return fmt.Errorf("list entitlement overrides: %w", err)
	}
	limits, err := pkg.Limits.Merge(overrides)
	if err != nil {
		return err
	}
	limit, err := limits.For(check.Feature)
	if err != nil {
		return err
	}
	if limit.Unlimited {
		return nil
	}
	current, err := s.count(ctx, check.OrganizationID, check.Feature, check.SubjectID)
	if err != nil {
		return err
	}
	if !limit.Allows(current, check.Requested) {
		return billing.LimitReached(check.Feature, limit.Value, current)
	}
	return nil
}
