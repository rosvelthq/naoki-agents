package output

import (
	"context"

	"naokiagents/service/core/domain/slack"
)

// SlackIntegrationRepository persists one Slack incoming-webhook connection per
// organization. The webhook URL is stored so outbound notifications can POST to
// it; no endpoint ever returns the webhook URL.
type SlackIntegrationRepository interface {
	// Upsert inserts or refreshes the integration keyed by organization_id.
	// Returns the row id.
	Upsert(ctx context.Context, integration slack.Integration) (string, error)

	// GetByOrganization returns the organization's integration, or nil when the
	// org has not connected Slack yet.
	GetByOrganization(ctx context.Context, organizationID string) (*slack.Integration, error)

	// DeleteByOrganization removes the organization's integration (disconnect).
	DeleteByOrganization(ctx context.Context, organizationID string) error
}
