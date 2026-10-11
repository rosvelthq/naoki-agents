package naokifileevaluation

import (
	"encoding/json"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue"
	"naokiagents/service/core/domain/job"
)

type JobRequest struct {
	jobenqueue.JobConfiguration
	RepositoryID      string
	IdempotencySuffix string
	Payload           JobPayload
}

var (
	_ interfaces.JobEnqueueRequest = JobRequest{}
	_ interfaces.JobEnqueueLockKey = JobRequest{}
)

func (JobRequest) Kind() job.Kind { return job.KindNaokifileEvaluation }

func (r JobRequest) IdempotencyKey() string {
	key := "repo:" + r.RepositoryID + ":naokifile-evaluation"
	if r.IdempotencySuffix != "" {
		key += ":" + r.IdempotencySuffix
	}
	return r.JobConfiguration.IdempotencyKeyOrDefaults(key)
}

func (r JobRequest) LockKey() string {
	if r.RepositoryID == "" {
		return ""
	}
	return "repo:" + r.RepositoryID
}

func (r JobRequest) MaxAttempts() int {
	return r.JobConfiguration.MaxAttemptsOrDefaults(job.DefaultMaxAttempts)
}

func (r JobRequest) PayloadBytes() ([]byte, error) {
	p := r.Payload
	if p.RepositoryID == "" {
		p.RepositoryID = r.RepositoryID
	}
	return json.Marshal(p)
}
