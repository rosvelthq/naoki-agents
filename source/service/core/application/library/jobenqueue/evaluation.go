package jobenqueue

import "encoding/json"

// Evaluation is the canonical TICKETS_EVALUATION job payload shape.
type Evaluation struct {
	Tickets    []string `json:"tickets"`
	SummaryRef *string  `json:"summary_ref,omitempty"`
}

// PayloadBytes returns JSON suitable for job.Job.Payload.
func (e Evaluation) PayloadBytes() ([]byte, error) {
	return json.Marshal(e)
}
