package outboundsync

import "naokiagents/core/ports/output"

// Command carries the inputs for an outbound sync cycle.
type Command struct {
	ProjectID string
	Source    string // tracker type, e.g. "notion"
	Tracker   output.IssueTracker
}
