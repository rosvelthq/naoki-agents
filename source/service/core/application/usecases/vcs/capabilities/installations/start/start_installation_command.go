package start

import "naokiagents/service/core/application/interfaces"

// Command initiates the GitHub App install flow.
// UserID is the Naoki account id of the currently-authenticated user.
// Installations are global — not scoped to any organization.
type Command struct {
	interfaces.UseCaseBaseCommand
	UserID string
}
