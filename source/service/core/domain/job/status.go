package job

import "fmt"

// Status is the lifecycle state of a job. Queued → Running → terminal
// (Succeeded | Failed | Cancelled). A crash-class failure on a Running job
// can return it to Queued (consuming an attempt) via [output.JobQueue.Fail];
// that transition is modelled here.
type Status string

const (
	StatusQueued     Status = "QUEUED"
	StatusRunning    Status = "RUNNING"
	StatusSucceeded  Status = "SUCCEEDED"
	StatusFailed     Status = "FAILED"
	StatusUnworkable Status = "UNWORKABLE"
	StatusCancelled  Status = "CANCELLED"
)

var validTransitions = map[Status][]Status{
	StatusQueued:     {StatusRunning, StatusCancelled},
	StatusRunning:    {StatusSucceeded, StatusFailed, StatusUnworkable, StatusCancelled, StatusQueued},
	StatusSucceeded:  {},
	StatusFailed:     {},
	StatusUnworkable: {},
	StatusCancelled:  {},
}

// IsTerminal reports whether s is one of Succeeded / Failed / Unworkable / Cancelled.
func (s Status) IsTerminal() bool {
	return s == StatusSucceeded || s == StatusFailed || s == StatusUnworkable || s == StatusCancelled
}

// CanTransitionTo checks whether a direct transition from s to next is
// allowed by the lifecycle rules. A same-status "transition" is allowed
// (no-op).
func (s Status) CanTransitionTo(next Status) bool {
	if s == next {
		return true
	}
	for _, t := range validTransitions[s] {
		if t == next {
			return true
		}
	}
	return false
}

// ValidateTransition returns nil for an allowed transition and a descriptive
// error otherwise. Same-status transitions are allowed (caller decides what
// they mean — often a no-op write).
func (s Status) ValidateTransition(next Status) error {
	if s.CanTransitionTo(next) {
		return nil
	}
	return fmt.Errorf("invalid job transition from %q to %q", s, next)
}

func (s Status) String() string { return string(s) }
