package jobenqueue

import "encoding/json"

// Decomposition is the canonical DECOMPOSITION job payload shape.
type Decomposition struct {
	TicketID      string `json:"ticket_id"`
	EvaluationRef string `json:"evaluation_ref"`
}

// PayloadBytes returns JSON suitable for job.Job.Payload.
func (d Decomposition) PayloadBytes() ([]byte, error) {
	return json.Marshal(d)
}
