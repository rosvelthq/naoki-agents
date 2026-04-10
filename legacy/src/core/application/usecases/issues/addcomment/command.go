package addcomment

// Command carries the input for adding a comment to an internal issue.
type Command struct {
	IssueID  string
	ParentID string // optional; set for threaded replies
	Author   string
	Role     string // "agent", "human", "system"
	Kind     string // "comment", "question", "answer", "decision", "blocker", "decomposition"
	Body     string // markdown, may contain <naoki-meta> XML blocks
}
