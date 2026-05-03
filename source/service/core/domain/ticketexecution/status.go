// Package ticketexecution is the domain type for the per-attempt log of
// the EXECUTION worker. One Attempt is created at the start of an
// execution run (status RUNNING) and Updated to a terminal status when
// the run finishes; this guarantees a row exists even if the worker
// crashes mid-run.
//
// Spec: .context/plan/IP-184/22-flow-workers/05-execution-domain.md
package ticketexecution

// Status is the lifecycle state of a single execution attempt. The row
// is created in StatusRunning by the process step and transitioned to a
// terminal status by the apply step (or by the reaper / worker pool on
// crash recovery).
type Status string

const (
	// StatusRunning is the initial state — the row exists, the agent
	// loop is still in flight (or the worker crashed before recording a
	// terminal status; see reaper).
	StatusRunning Status = "RUNNING"

	// StatusSucceeded means the agent loop finished and produced a
	// reviewable diff. Apply transitions the ticket forward.
	StatusSucceeded Status = "SUCCEEDED"

	// StatusFailed means the agent loop hit a non-recoverable error
	// (provider error, tool error, setup failure, etc.).
	StatusFailed Status = "FAILED"

	// StatusAborted means the run was cancelled (user-initiated or
	// system shutdown) before reaching a terminal verdict.
	StatusAborted Status = "ABORTED"

	// StatusGaveUp means the agent itself decided it could not complete
	// the task (StoppedReasonGaveUp). The run finished cleanly but
	// produced no usable diff.
	StatusGaveUp Status = "GAVE_UP"
)

// IsValid reports whether s is a recognised execution status.
func (s Status) IsValid() bool {
	switch s {
	case StatusRunning, StatusSucceeded, StatusFailed, StatusAborted, StatusGaveUp:
		return true
	}
	return false
}

// IsTerminal reports whether s is a final status (i.e. not RUNNING).
func (s Status) IsTerminal() bool {
	return s.IsValid() && s != StatusRunning
}
