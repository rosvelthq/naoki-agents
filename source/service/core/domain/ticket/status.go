package ticket

import "fmt"

// Status represents the lifecycle state of a ticket.
type Status string

const (
	StatusBacklog   Status = "BACKLOG"
	StatusTodo      Status = "TODO"
	StatusDoing     Status = "DOING"
	StatusReviewing Status = "REVIEWING"
	StatusBlocked   Status = "BLOCKED"
	StatusDone      Status = "DONE"
	StatusCancelled Status = "CANCELLED"
)

var validTransitions = map[Status][]Status{
	StatusBacklog:   {StatusTodo, StatusCancelled},
	StatusTodo:      {StatusDoing, StatusBlocked, StatusCancelled},
	StatusDoing:     {StatusReviewing, StatusBlocked, StatusCancelled, StatusTodo},
	StatusReviewing: {StatusDoing, StatusDone, StatusBlocked, StatusCancelled},
	StatusBlocked:   {StatusTodo},
	StatusDone:      {},
	StatusCancelled: {StatusTodo},
}

func (s Status) String() string {
	return string(s)
}

// IsProcessable returns true for statuses where the ticket can be picked up
// for processing (backlog and todo).
func (s Status) IsProcessable() bool {
	return s == StatusBacklog || s == StatusTodo
}

// IsFinal returns true for terminal statuses (done, cancelled).
func (s Status) IsFinal() bool {
	return s == StatusDone || s == StatusCancelled
}

// IsBlocked returns true when the ticket is in blocked state.
func (s Status) IsBlocked() bool {
	return s == StatusBlocked
}

// CanTransitionTo checks whether transitioning from s to next is allowed.
func (s Status) CanTransitionTo(next Status) bool {
	targets, ok := validTransitions[s]
	if !ok {
		return false
	}
	for _, t := range targets {
		if t == next {
			return true
		}
	}
	return false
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
