package listcomments

// Command carries the filter, sort, and pagination parameters for listing
// comments on an issue.
type Command struct {
	IssueID string
	Kind    string // optional filter
	Role    string // optional filter
	Since   string // RFC 3339, optional
	Cursor  string // opaque cursor (comment ID)
	Limit   int    // 0 = default
}
