package output

import (
	"context"

	"naokiagents/service/core/domain/runtimesettings"
)

// OrgRuntimeSettingsRepository stores organization-level runtime policy.
// Get returns zero Settings when the organization has not customized policy.
type OrgRuntimeSettingsRepository interface {
	Get(ctx context.Context, organizationID string) (runtimesettings.Settings, error)
	Upsert(ctx context.Context, organizationID string, settings runtimesettings.Settings) error
}
