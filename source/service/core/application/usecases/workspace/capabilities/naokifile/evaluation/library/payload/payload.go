package payload

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Payload is the JSON shape for NAOKIFILE_EVALUATION jobs.
type Payload struct {
	RepositoryID string `json:"repository_id"`
}

func DecodePayload(raw []byte) (Payload, error) {
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Payload{}, fmt.Errorf("decode payload: %w", err)
	}
	if p.RepositoryID == "" {
		return Payload{}, errors.New("payload: empty repository_id")
	}
	return p, nil
}

func Marshal(p Payload) ([]byte, error) {
	return json.Marshal(p)
}
