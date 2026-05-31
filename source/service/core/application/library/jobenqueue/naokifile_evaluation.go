package jobenqueue

import "encoding/json"

// NaokifileEvaluation is the canonical NAOKIFILE_EVALUATION job payload shape.
type NaokifileEvaluation struct {
	RepositoryID string `json:"repository_id"`
}

// PayloadBytes returns JSON suitable for job.Job.Payload.
func (n NaokifileEvaluation) PayloadBytes() ([]byte, error) {
	return json.Marshal(n)
}
