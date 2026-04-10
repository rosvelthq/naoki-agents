package inboundsync

import "naokiagents/core/ports/output"

// Command carries the inputs for an inbound sync cycle.
type Command struct {
	ProjectID string
	Source    string // tracker type, e.g. "notion"
	AgentID   string
	Tracker   output.IssueTracker
}
