package publishticket

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	TicketID string
	// SkipAutoSync disables the MergePR→GIT_SYNC_BASE chain. Set by the
	// GIT_SYNC_BASE worker when re-entering Publish after a successful sync
	// so a still-blocked merge does not loop.
	SkipAutoSync bool
}
