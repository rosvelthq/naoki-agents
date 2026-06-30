package currentorganization

import (
	"context"
	"strings"
)

type contextOrgKey struct{}

// WithContextOrganizationID stores the active organization on a Go context.
func WithContextOrganizationID(ctx context.Context, orgID string) context.Context {
	orgID = strings.TrimSpace(orgID)
	if orgID == "" {
		return ctx
	}
	return context.WithValue(ctx, contextOrgKey{}, orgID)
}

// IDFromContext returns the organization ID bound on ctx, if any.
func IDFromContext(ctx context.Context) string {
	v, _ := ctx.Value(contextOrgKey{}).(string)
	return strings.TrimSpace(v)
}
