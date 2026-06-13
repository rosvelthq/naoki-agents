package payload

import "encoding/json"

// Payload is the JSON shape for REPOSITORY_INITIALIZATION jobs.
type Payload struct {
	InstallationID string `json:"installation_id"`
	TemplateID     string `json:"template_id"`
	RepositoryName string `json:"repository_name"`
	Description    string `json:"description"`
	Private        bool   `json:"private"`
	ProjectID      string `json:"project_id"`
	UserID         string `json:"user_id"`
}

func DecodePayload(raw []byte) (Payload, error) {
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Payload{}, err
	}
	return p, nil
}
