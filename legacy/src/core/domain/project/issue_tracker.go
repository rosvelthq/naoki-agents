package project

type IssueTrackerRef struct {
	ID                  string
	Type                string // e.g., "notion", "github", "linear"
	DashboardID         string
	AgentAssigneeValue  string
	ProcessableStatuses []string
	Enabled             bool
}
