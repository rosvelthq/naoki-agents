package update

import (
	"time"

	"naokiagents/service/core/application/interfaces"
)

type Command struct {
	interfaces.UseCaseBaseCommand
	TicketID    string
	Name        *string
	Description *string
	Priority    *int
	// AssignedAgentID — nil means "don't touch". Non-nil semantics: empty string
	// clears the assignment, non-empty sets it to that agent id.
	AssignedAgentID *string
	// DueDate sets the due date when non-nil; ClearDueDate removes it. Both
	// unset leaves it as it is.
	DueDate      *time.Time
	ClearDueDate bool
}
