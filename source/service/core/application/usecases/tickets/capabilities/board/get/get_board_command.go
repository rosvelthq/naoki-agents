package get

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	// AccountID is the caller. Projects the account may not read tickets in
	// are silently skipped, mirroring the per-project board access model.
	AccountID string
	// ProjectID optionally restricts the board to a single project. Empty
	// means the org-wide "All tickets" board across every visible project.
	ProjectID string
}
