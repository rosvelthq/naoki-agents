package issue

import "fmt"

type Status string

const (
	StatusBacklog    Status = "backlog"
	StatusTodo       Status = "todo"
	StatusInProgress Status = "in_progress"
	StatusDone       Status = "done"
	StatusCancelled  Status = "cancelled"
)

func (s Status) IsProcessable() bool {
	switch s {
	case StatusBacklog, StatusTodo:
		return true
	default:
		return false
	}
}

func (s Status) String() string {
	return string(s)
}

// IsFinal returns true for terminal statuses that cannot transition further.
func (s Status) IsFinal() bool {
	return s == StatusDone || s == StatusCancelled
}

// validTransitions maps each status to its allowed next statuses.
var validTransitions = map[Status][]Status{
	StatusBacklog:    {StatusTodo, StatusCancelled},
	StatusTodo:       {StatusInProgress, StatusCancelled},
	StatusInProgress: {StatusTodo, StatusDone, StatusCancelled},
	StatusDone:       {StatusTodo},
}

// CanTransitionTo reports whether moving from s to next is allowed.
func (s Status) CanTransitionTo(next Status) bool {
	for _, allowed := range validTransitions[s] {
		if allowed == next {
			return true
		}
	}
	return false
}

// ValidateTransition returns an error if the transition from s to next is not
// allowed by the issue lifecycle.
func (s Status) ValidateTransition(next Status) error {
	if s == next {
		return nil
	}
	if !s.CanTransitionTo(next) {
		return fmt.Errorf("invalid status transition from %q to %q", s, next)
	}
	return nil
}
