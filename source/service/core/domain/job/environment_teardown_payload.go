package job

import "encoding/json"

// EnvironmentTeardownPayload is the JSON for KindEnvironmentTeardown jobs.
type EnvironmentTeardownPayload struct {
	TicketID string `json:"ticket_id"`
}

func MarshalEnvironmentTeardownPayload(p EnvironmentTeardownPayload) []byte {
	b, _ := json.Marshal(p)
	return b
}

func UnmarshalEnvironmentTeardownPayload(raw []byte) (EnvironmentTeardownPayload, error) {
	var p EnvironmentTeardownPayload
	err := json.Unmarshal(raw, &p)
	return p, err
}
