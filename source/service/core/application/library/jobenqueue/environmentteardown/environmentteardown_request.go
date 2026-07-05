package environmentteardown

import (
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue"
	"naokiagents/service/core/domain/job"
)

type JobPayload struct {
	TicketID string `json:"ticket_id"`
}

type JobRequest struct {
	jobenqueue.JobConfiguration
	TicketID string
}

var (
	_ interfaces.JobEnqueueRequest = JobRequest{}
	_ interfaces.JobEnqueueLockKey = JobRequest{}
)

func (JobRequest) Kind() job.Kind { return job.KindEnvironmentTeardown }

func (r JobRequest) IdempotencyKey() string {
	defaultKey := fmt.Sprintf("environment-teardown:%s", r.TicketID)
	return r.JobConfiguration.IdempotencyKeyOrDefaults(defaultKey)
}

func (r JobRequest) LockKey() string { return r.IdempotencyKey() }

func (r JobRequest) MaxAttempts() int {
	return r.JobConfiguration.MaxAttemptsOrDefaults(job.DefaultMaxAttempts)
}

func (r JobRequest) PayloadBytes() ([]byte, error) {
	return json.Marshal(JobPayload{TicketID: r.TicketID})
}
