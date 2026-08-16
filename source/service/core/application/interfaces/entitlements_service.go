package interfaces

import (
	"context"

	"naokiagents/service/core/domain/billing"
)

// EntitlementCheck is the COUNT-then-create quota probe.
// SubjectID is required only for FeatureThreadsPerTicket (ticket ID).
type EntitlementCheck struct {
	OrganizationID string
	Feature        billing.Feature
	Requested      int64
	SubjectID      string
}

// EntitlementValue is one dimension in a snapshot.
// Current is nil for threads_per_ticket (needs a ticket) and when unused.
type EntitlementValue struct {
	Limit   billing.Limit
	Current *int64
}

// EntitlementsSnapshot is the effective package, subscription, and usage.
type EntitlementsSnapshot struct {
	Package      billing.Package
	Subscription billing.Subscription
	Values       map[billing.Feature]EntitlementValue
}

// EntitlementsService resolves package + overrides and enforces COUNT quotas.
type EntitlementsService interface {
	Snapshot(ctx context.Context, organizationID string) (EntitlementsSnapshot, error)
	Check(ctx context.Context, check EntitlementCheck) error
	// CheckWithinQuota rejects when any org-level count already exceeds its finite cap.
	// threads_per_ticket is per-ticket and is not part of this org freeze.
	CheckWithinQuota(ctx context.Context, organizationID string) error
}
