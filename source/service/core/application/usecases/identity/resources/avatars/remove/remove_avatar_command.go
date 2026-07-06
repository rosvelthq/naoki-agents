package remove

import "naokiagents/service/core/application/interfaces"

// Command removes the acting account's avatar (owner-only, D-19).
type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID string
}
