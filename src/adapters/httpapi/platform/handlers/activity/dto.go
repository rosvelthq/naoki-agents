package activity

// ---------------------------------------------------------------------------
// Responses
// ---------------------------------------------------------------------------

type EventResponse struct {
	ID        string `json:"id"`
	IssueID   string `json:"issue_id"`
	ProjectID string `json:"project_id"`
	EventType string `json:"event_type"`
	Payload   string `json:"payload"`
	CreatedAt string `json:"created_at"`
}

type ListEventsResponse struct {
	Events []EventResponse `json:"events"`
}
