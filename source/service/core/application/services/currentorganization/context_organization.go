package currentorganization

import (
	"context"

	"naokiagents/service/core/ports/input"
)

// WithContextOrganizationID stores the active organization on a Go context.
func WithContextOrganizationID(ctx context.Context, orgID string) context.Context {
	return input.WithContextOrganizationID(ctx, orgID)
}

// IDFromContext returns the organization ID bound on ctx, if any.
func IDFromContext(ctx context.Context) string {
	return input.OrganizationIDFromContext(ctx)
}
