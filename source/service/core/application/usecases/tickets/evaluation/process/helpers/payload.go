package helpers

import evalpayload "naokiagents/service/core/application/usecases/tickets/evaluation/evalpayload"

// Payload is the evaluation job queue payload shape.
type Payload = evalpayload.Payload

// DecodePayload parses raw bytes from job.Job.Payload.
func DecodePayload(raw []byte) (Payload, error) {
	return evalpayload.DecodePayload(raw)
}
