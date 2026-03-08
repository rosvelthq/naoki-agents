package job

import "time"

type Checkpoint struct {
	Phase           Phase
	PlanSnapshot    string
	ProgressSummary string
	KeyDecisions    []string
	LastErrors      []string
	ToolOutputs     []string
	Timestamp       time.Time
}
