package update

import "naokiagents/service/core/application/interfaces"

type Command struct {
	interfaces.UseCaseBaseCommand
	OrganizationID string
	TicketID       string
	Name           *string
	Description    *string
	Priority       *int
	// AssignedAgentID — nil means "don't touch". Non-nil semantics: empty string
	// clears the assignment, non-empty sets it to that agent id.
	AssignedAgentID *string
}
