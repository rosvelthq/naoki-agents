package outboundping

import (
	"encoding/json"
	"fmt"
)

type Payload struct {
	Template string `json:"template"`
	Channel  string `json:"channel"`
	Status   string `json:"status"`
	Note     string `json:"note,omitempty"`
}

func DecodePayload(raw []byte) (Payload, error) {
	var p Payload
	if err := json.Unmarshal(raw, &p); err != nil {
		return Payload{}, fmt.Errorf("outboundping payload: %w", err)
	}
	return p, nil
}
