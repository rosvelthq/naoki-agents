package supabasebranchprovision

import (
	"encoding/json"
	"fmt"
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue"
	"naokiagents/service/core/domain/job"
)

type JobPayload struct {
	AssignmentID string `json:"assignment_id"`
}
type JobRequest struct {
	jobenqueue.JobConfiguration
	AssignmentID string
}

var _ interfaces.JobEnqueueRequest = JobRequest{}

func (JobRequest) Kind() job.Kind { return job.KindSupabaseBranchProvision }
func (r JobRequest) IdempotencyKey() string {
	return r.JobConfiguration.IdempotencyKeyOrDefaults(fmt.Sprintf("supabase-branch:%s", r.AssignmentID))
}
func (r JobRequest) MaxAttempts() int {
	return r.JobConfiguration.MaxAttemptsOrDefaults(job.DefaultMaxAttempts)
}
func (r JobRequest) PayloadBytes() ([]byte, error) {
	return json.Marshal(JobPayload{AssignmentID: r.AssignmentID})
}
func Unmarshal(raw []byte) (JobPayload, error) {
	var p JobPayload
	err := json.Unmarshal(raw, &p)
	return p, err
}
