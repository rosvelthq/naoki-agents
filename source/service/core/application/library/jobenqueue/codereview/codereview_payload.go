package codereview

type JobPayload struct {
	InstallationID string `json:"installation_id"`
	RepoFullName   string `json:"repo_full_name"`
	PRNumber       int    `json:"pr_number"`
	TicketID       string `json:"ticket_id,omitempty"`
	AttemptID      string `json:"attempt_id,omitempty"`
}
