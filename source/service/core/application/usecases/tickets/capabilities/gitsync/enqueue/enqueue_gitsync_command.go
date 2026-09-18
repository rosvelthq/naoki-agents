package enqueue

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	TicketID       string
	OrganizationID string
	BaseBranch     string
	HeadBranch     string
	// PublishAfter asks the GIT_SYNC_BASE worker to run Publish after a
	// successful sync (platform-owned Publish → sync → merge chain).
	PublishAfter bool
}
