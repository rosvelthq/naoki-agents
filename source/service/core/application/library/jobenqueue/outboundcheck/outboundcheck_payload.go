package outboundcheck

import "naokiagents/service/core/domain/outbound"

type JobPayload struct {
	Scope outbound.Scope `json:"scope"`
}
