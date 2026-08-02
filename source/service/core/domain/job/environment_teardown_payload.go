package job

import "encoding/json"

// EnvironmentTeardownPayload is the JSON for KindEnvironmentTeardown jobs.
//
// EnvironmentID targets a single environment; when empty the job tears down every
// environment of TicketID (the ticket-move path). Reboot re-provisions the torn down
// environment from its own blueprint once teardown completes.
type EnvironmentTeardownPayload struct {
	TicketID      string `json:"ticket_id"`
	EnvironmentID string `json:"environment_id,omitempty"`
	Reboot        bool   `json:"reboot,omitempty"`
	CreatedBy     string `json:"created_by,omitempty"`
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
