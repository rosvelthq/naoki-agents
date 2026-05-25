package ticket

import (
	"fmt"

	"naokiagents/service/core/domain/utilities/maps"
)

// Status represents the lifecycle state of a ticket.
type Status string

const (
	StatusBacklog    Status = "BACKLOG"
	StatusToDo       Status = "TO_DO"
	StatusInProgress Status = "IN_PROGRESS"
	StatusInReview   Status = "IN_REVIEW"
	StatusBlocked    Status = "BLOCKED"
	StatusDone       Status = "DONE"
	StatusDelivered  Status = "DELIVERED"
	StatusCancelled  Status = "CANCELLED"
)

var validTransitions = map[Status][]Status{
	StatusBacklog:    {StatusToDo, StatusCancelled},
	StatusToDo:       {StatusInProgress, StatusBlocked, StatusCancelled},
	StatusInProgress: {StatusInReview, StatusBlocked, StatusCancelled, StatusToDo},
	StatusInReview:   {StatusInProgress, StatusDone, StatusBlocked, StatusCancelled},
	StatusBlocked:    {StatusToDo},
	StatusDone:       {StatusDelivered},
	StatusDelivered:  {},
	StatusCancelled:  {StatusToDo},
}

func (s Status) String() string {
	return string(s)
}

// IsProcessable returns true for statuses where the ticket can be picked up
// for processing (backlog and to_do).
func (s Status) IsProcessable() bool {
	return s == StatusBacklog || s == StatusToDo
}

// IsFinal returns true for terminal statuses (delivered, cancelled).
// DONE is not final: tickets can move from DONE to DELIVERED.
func (s Status) IsFinal() bool {
	return s == StatusDelivered || s == StatusCancelled
}

// IsBlocked returns true when the ticket is in blocked state.
func (s Status) IsBlocked() bool {
	return s == StatusBlocked
}

// CanTransitionTo checks whether transitioning from s to next is allowed.
func (s Status) CanTransitionTo(next Status) bool {
	return maps.KeyHasItem(validTransitions, s, next)
}

// ValidateTransition returns nil if the transition is allowed or a no-op
// (same status). Returns an error describing the invalid transition otherwise.
func (s Status) ValidateTransition(next Status) error {
	if s == next {
		return nil
	}
	if !s.CanTransitionTo(next) {
		return fmt.Errorf("invalid transition from %q to %q", s, next)
	}
	return nil
}
