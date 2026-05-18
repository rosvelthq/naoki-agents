package job

import "fmt"

// Status is the lifecycle state of a job row in orc_jobs.
// State machine (3 states):
//
//	QUEUED → RUNNING → FINISHED
//	RUNNING → QUEUED (snooze or fail-with-retry)
//
// Terminal: FINISHED.
type Status string

const (
	StatusQueued   Status = "QUEUED"
	StatusRunning  Status = "RUNNING"
	StatusFinished Status = "FINISHED"
)

// LogStatus is the operational detail stored in orc_job_logs.
// Every claim writes a RUNNING log row; every resolution updates it.
type LogStatus string

const (
	LogStatusRunning    LogStatus = "RUNNING"
	LogStatusSnoozed    LogStatus = "SNOOZED"
	LogStatusSucceeded  LogStatus = "SUCCEEDED"
	LogStatusFailed     LogStatus = "FAILED"
	LogStatusUnworkable LogStatus = "UNWORKABLE"
	LogStatusExpired    LogStatus = "EXPIRED"
	LogStatusCancelled  LogStatus = "CANCELLED"
)

var validTransitions = map[Status][]Status{
	StatusQueued:   {StatusRunning, StatusFinished},
	StatusRunning:  {StatusQueued, StatusFinished},
	StatusFinished: {},
}

// IsTerminal reports whether s is FINISHED.
func (s Status) IsTerminal() bool {
	return s == StatusFinished
}

// CanTransitionTo checks whether a direct transition from s to next is
// allowed by the lifecycle rules. A same-status "transition" is allowed (no-op).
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
// error otherwise. Same-status transitions are allowed.
func (s Status) ValidateTransition(next Status) error {
	if s.CanTransitionTo(next) {
		return nil
	}
	return fmt.Errorf("invalid job transition from %q to %q", s, next)
}

func (s Status) String() string    { return string(s) }
func (s LogStatus) String() string { return string(s) }
