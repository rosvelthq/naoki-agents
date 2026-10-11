package naokifileevaluation

type JobPayload struct {
	RepositoryID   string `json:"repository_id"`
	OrganizationID string `json:"organization_id,omitempty"`
	ProjectID      string `json:"project_id,omitempty"`
	RevisionID     string `json:"revision_id,omitempty"`
	EvaluationID   string `json:"evaluation_id,omitempty"`
	Operation      string `json:"operation,omitempty"`
	DocumentHash   string `json:"document_hash,omitempty"`
	BaseCommitSHA  string `json:"base_commit_sha,omitempty"`
	ConfigHash     string `json:"config_hash,omitempty"`
}
