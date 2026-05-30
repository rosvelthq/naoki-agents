package library

import "encoding/json"

// ExecutedPayloadAttemptID reads attempt.id from a Kind=EXECUTED payload.
func ExecutedPayloadAttemptID(payload json.RawMessage) (string, error) {
	var doc struct {
		Attempt struct {
			ID string `json:"ID"`
		} `json:"attempt"`
	}
	if err := json.Unmarshal(payload, &doc); err != nil {
		return "", err
	}
	return doc.Attempt.ID, nil
}
