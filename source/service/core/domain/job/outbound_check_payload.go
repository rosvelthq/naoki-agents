package job

import (
	"encoding/json"

	"naokiagents/service/core/domain/outbound"
)

// OutboundCheckPayload is the JSON for KindOutboundCheck jobs.
type OutboundCheckPayload struct {
	Scope outbound.Scope `json:"scope"`
}

func MarshalOutboundCheckPayload(p OutboundCheckPayload) []byte {
	b, _ := json.Marshal(p)
	return b
}

func UnmarshalOutboundCheckPayload(raw []byte) (OutboundCheckPayload, error) {
	var p OutboundCheckPayload
	err := json.Unmarshal(raw, &p)
	return p, err
}
