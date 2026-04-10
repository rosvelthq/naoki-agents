package updateissue

// Command represents a partial update — only non-nil fields are applied.
type Command struct {
	IssueID     string
	Title       *string
	Description *string
	Priority    *string  // "low", "medium", "high", "urgent"
	Labels      []string // nil means no change; non-nil replaces
	Assignee    *string
	DueDate     *string // RFC 3339; pointer to empty string clears the field
}
