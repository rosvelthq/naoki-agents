// Package jobenqueue holds queue payload writers for cross-pipeline job enqueue paths.
// Workers decode via each pipeline's library/payload (L-JOB-04); upstream callers import
// here, not downstream pipeline trees (P-JOB-01).
//
// Shapes: Execution, Decomposition, Evaluation, NaokifileEvaluation.
package jobenqueue

import "encoding/json"

// Execution is the canonical TICKETS_EXECUTION job payload shape.
type Execution struct {
	TicketID      string  `json:"ticket_id"`
	EvaluationRef *string `json:"evaluation_ref,omitempty"`
}

// PayloadBytes returns JSON suitable for job.Job.Payload.
func (e Execution) PayloadBytes() ([]byte, error) {
	return json.Marshal(e)
}
