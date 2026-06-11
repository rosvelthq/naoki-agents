package ticketsevaluation

import (
	"encoding/json"
	"fmt"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue"
	"naokiagents/service/core/domain/job"
)

type JobRequest struct {
	jobenqueue.JobConfiguration
	Tickets    []string
	SummaryRef *string
	ProjectID  string
}

var (
	_ interfaces.JobEnqueueRequest  = JobRequest{}
	_ interfaces.JobEnqueueLockKey  = JobRequest{}
	_ interfaces.JobEnqueuePriority = JobRequest{}
)

func (JobRequest) Kind() job.Kind { return job.KindEvaluation }

func (r JobRequest) IdempotencyKey() string {
	defaultKey := ""
	if len(r.Tickets) > 0 {
		defaultKey = fmt.Sprintf("ticket:%s:%s", r.Tickets[0], strings.ToLower(string(job.KindEvaluation)))
	}
	return r.JobConfiguration.IdempotencyKeyOrDefaults(defaultKey)
}

func (r JobRequest) LockKey() string {
	if r.ProjectID == "" {
		return ""
	}
	return "project:" + r.ProjectID
}

func (r JobRequest) MaxAttempts() int {
	return r.JobConfiguration.MaxAttemptsOrDefaults(job.DefaultMaxAttempts)
}

func (r JobRequest) JobPriority() int {
	return r.JobConfiguration.PriorityOrDefaults(0)
}

func (r JobRequest) PayloadBytes() ([]byte, error) {
	if len(r.Tickets) == 0 {
		return nil, fmt.Errorf("evaluation enqueue: tickets must be non-empty")
	}
	return json.Marshal(JobPayload{Tickets: r.Tickets, SummaryRef: r.SummaryRef})
}
