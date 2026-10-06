package create

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID string
	ProjectID string
	// Name and Description come from what the user wrote to open the session
	// (its first message). Empty keeps the generic defaults.
	Name        string
	Description string
}
