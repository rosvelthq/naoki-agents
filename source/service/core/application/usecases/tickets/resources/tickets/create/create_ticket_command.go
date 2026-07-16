package create

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	AccountID       string
	TrackerID       string
	Name            string
	Description     string
	Priority        *int
	AssignedAgentID *string
	Status          *string
	// Kind selects the ticket kind. Empty or "STANDARD" creates a normal pipeline
	// ticket. "INTERACTIVE" creates an interactive workspace session: the ticket is
	// opened IN_PROGRESS with a chat and worklog thread plus session state, so the
	// user can iterate live. Interactive creation requires the session dependencies
	// to be wired (see NewUseCase); otherwise it returns an error.
	Kind *string
}
