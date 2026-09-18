package job

import "encoding/json"

// GitSyncBasePayload is the JSON for KindGitSyncBase jobs (boot → merge → close).
type GitSyncBasePayload struct {
	TicketID      string `json:"ticket_id"`
	EnvironmentID string `json:"environment_id,omitempty"`
	BaseBranch    string `json:"base_branch,omitempty"`
	HeadBranch    string `json:"head_branch,omitempty"`
	// PublishAfter: after a successful sync, the worker runs manual Publish
	// (MergePR → DONE). Set by Publish when merge is blocked by a dirty base.
	PublishAfter bool `json:"publish_after,omitempty"`
}

func MarshalGitSyncBasePayload(p GitSyncBasePayload) []byte {
	b, _ := json.Marshal(p)
	return b
}

func UnmarshalGitSyncBasePayload(raw []byte) (GitSyncBasePayload, error) {
	var p GitSyncBasePayload
	err := json.Unmarshal(raw, &p)
	return p, err
}
