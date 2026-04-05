package transitionstatus

type Command struct {
	IssueID   string
	NewStatus string // target status
}
