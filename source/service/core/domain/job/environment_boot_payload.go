package job

import "encoding/json"

// EnvironmentBootPayload is the JSON for KindEnvironmentBoot jobs.
type EnvironmentBootPayload struct {
	EnvironmentID string `json:"environment_id"`
}

func MarshalEnvironmentBootPayload(p EnvironmentBootPayload) []byte {
	b, _ := json.Marshal(p)
	return b
}

func UnmarshalEnvironmentBootPayload(raw []byte) (EnvironmentBootPayload, error) {
	var p EnvironmentBootPayload
	err := json.Unmarshal(raw, &p)
	return p, err
}
