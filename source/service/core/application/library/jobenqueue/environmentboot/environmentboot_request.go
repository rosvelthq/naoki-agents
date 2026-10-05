package environmentboot

import (
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue"
	"naokiagents/service/core/domain/job"
)

type JobPayload struct {
	EnvironmentID string `json:"environment_id"`
}

type JobRequest struct {
	jobenqueue.JobConfiguration
	EnvironmentID string
	ProjectID     string
	TicketID      string
}

var (
	_ interfaces.JobEnqueueRequest = JobRequest{}
	_ interfaces.JobEnqueueLockKey = JobRequest{}
	_ interfaces.JobEnqueueKeys    = JobRequest{}
)

func (JobRequest) Kind() job.Kind { return job.KindEnvironmentBoot }

func (r JobRequest) IdempotencyKey() string {
	defaultKey := fmt.Sprintf("environment-boot:%s", r.EnvironmentID)
	return r.JobConfiguration.IdempotencyKeyOrDefaults(defaultKey)
}

func (r JobRequest) LockKey() string {
	if r.ProjectID != "" {
		return "org:" + r.OrgID + ":project:" + r.ProjectID
	}
	return r.IdempotencyKey()
}

// Keys lists the ticket and project this job concerns.
func (r JobRequest) Keys() []string {
	return jobenqueue.Keys([]string{r.TicketID}, r.ProjectID, "")
}

func (r JobRequest) MaxAttempts() int {
	return r.JobConfiguration.MaxAttemptsOrDefaults(1)
}

func (r JobRequest) PayloadBytes() ([]byte, error) {
	return json.Marshal(JobPayload{EnvironmentID: r.EnvironmentID})
}
