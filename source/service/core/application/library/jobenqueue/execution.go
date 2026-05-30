// Package jobenqueue holds queue payload writers for cross-pipeline job enqueue paths.
// Workers decode via each pipeline's library/payload (L-JOB-04); callers import here,
// not downstream execution/evaluation trees (P-JOB-01).
package jobenqueue

import "encoding/json"

// Execution is the canonical TICKETS_EXECUTION job payload shape.
type Execution struct {
	TicketID      string
	EvaluationRef *string
}

// PayloadBytes returns JSON suitable for job.Job.Payload.
func (e Execution) PayloadBytes() ([]byte, error) {
	return json.Marshal(struct {
		TicketID      string  `json:"ticket_id"`
		EvaluationRef *string `json:"evaluation_ref,omitempty"`
	}{
		TicketID:      e.TicketID,
		EvaluationRef: e.EvaluationRef,
	})
}
