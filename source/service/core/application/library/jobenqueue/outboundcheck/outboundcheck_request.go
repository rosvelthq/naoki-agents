package outboundcheck

import (
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue"
	"naokiagents/service/core/domain/job"
	"naokiagents/service/core/domain/outbound"
)

type JobRequest struct {
	jobenqueue.JobConfiguration
	Scope outbound.Scope
}

var (
	_ interfaces.JobEnqueueRequest = JobRequest{}
	_ interfaces.JobEnqueueLockKey = JobRequest{}
)

func (JobRequest) Kind() job.Kind { return job.KindOutboundCheck }

func (r JobRequest) IdempotencyKey() string {
	defaultKey := fmt.Sprintf("outbound:%s:%s", r.Scope.Kind, r.Scope.Value)
	return r.JobConfiguration.IdempotencyKeyOrDefaults(defaultKey)
}

func (r JobRequest) LockKey() string {
	return r.IdempotencyKey()
}

func (r JobRequest) MaxAttempts() int {
	return r.JobConfiguration.MaxAttemptsOrDefaults(job.DefaultMaxAttempts)
}

func (r JobRequest) PayloadBytes() ([]byte, error) {
	return json.Marshal(JobPayload{Scope: r.Scope})
}
