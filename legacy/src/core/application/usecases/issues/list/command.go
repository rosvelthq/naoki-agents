package listissues

// Command carries the filter, sort, and pagination parameters.
type Command struct {
	ProjectID string
	Status    string // optional filter
	Priority  string // optional filter
	Assignee  string // optional filter
	Label     string // optional filter
	Search    string // LIKE search across title and description
	DueFrom   string // RFC 3339, optional
	DueTo     string // RFC 3339, optional
	Sort      string // "created_at" (default), "updated_at", "due_date", "priority"
	Cursor    string // opaque cursor (issue ID)
	Limit     int    // 0 = no limit
}
