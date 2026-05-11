package startinstall

import "naokiagents/service/core/application/interfaces"

// Command initiates the GitHub App install flow.
// UserID is the Naoki account id of the currently-authenticated user.
// InitiatingOrganizationID is captured for telemetry only — the resulting
// installation is global and never scoped to a tenant.
type Command struct {
	interfaces.UseCaseBaseCommand
	UserID                   string
	InitiatingOrganizationID string
}
