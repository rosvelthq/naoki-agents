package notion

import "naokiagents/core/domain/issue"

// Config holds configuration for the Notion issue tracker adapter.
type Config struct {
	DatabaseID           string
	AssigneeProperty     string
	StatusProperty       string
	PriorityProperty     string
	TitleProperty        string
	DescriptionProperty  string
	DueDateProperty      string
	ProcessableStatuses []string
	AgentAssigneeValue  string
	StatusMap           map[string]issue.Status
	ReverseStatusMap    map[issue.Status]string
	PriorityMap         map[string]issue.Priority
}

// DefaultConfig returns a Config with sensible defaults.
func DefaultConfig() Config {
	return Config{
		AssigneeProperty:    "Assignee",
		StatusProperty:      "Status",
		PriorityProperty:    "Priority",
		TitleProperty:       "Name",
		DescriptionProperty: "Description",
		DueDateProperty:     "Due Date",
		ProcessableStatuses: []string{"To Do"},
		StatusMap: map[string]issue.Status{
			"To Do":       issue.StatusTodo,
			"In Progress": issue.StatusInProgress,
			"Done":        issue.StatusDone,
			"Cancelled":   issue.StatusCancelled,
		},
		ReverseStatusMap: map[issue.Status]string{
			issue.StatusTodo:       "To Do",
			issue.StatusInProgress: "In Progress",
			issue.StatusDone:       "Done",
			issue.StatusCancelled:  "Cancelled",
		},
		PriorityMap: map[string]issue.Priority{
			"Low":    issue.PriorityLow,
			"Medium": issue.PriorityMedium,
			"High":   issue.PriorityHigh,
			"Urgent": issue.PriorityUrgent,
		},
	}
}
