package teardown

import "naokiagents/service/core/application/interfaces"

// Command targets a single environment through EnvironmentID, or every environment of
// TicketID when EnvironmentID is empty. Reboot re-provisions the environment from its
// own blueprint once the teardown completes.
type Command struct {
	interfaces.UseCaseBaseCommand
	EnvironmentID string
	TicketID      string
	Reboot        bool
	CreatedBy     string
}
