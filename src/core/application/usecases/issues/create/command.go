package createissue

type Command struct {
	ProjectID   string
	Title       string
	Description string
	Priority    string   // "low", "medium", "high", "urgent"; empty defaults to "medium"
	Labels      []string
	Assignee    string
	DueDate     string // RFC 3339; empty means no deadline
	Source      string // "manual", "notion", etc.; empty defaults to "manual"
	ExternalID  string
	ExternalURL string
}
