package repositoryinitialization

import (
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue"
	"naokiagents/service/core/domain/job"
)

type JobRequest struct {
	jobenqueue.JobConfiguration
	InstallationID string
	TemplateID     string
	RepositoryName string
	Description    string
	Private        bool
	ProjectID      string
	UserID         string
	Name           string
	SetupID        string
}

var (
	_ interfaces.JobEnqueueRequest = JobRequest{}
	_ interfaces.JobEnqueueLockKey = JobRequest{}
	_ interfaces.JobEnqueueKeys    = JobRequest{}
)

func (JobRequest) Kind() job.Kind { return job.KindRepositoryInitialization }

func (r JobRequest) IdempotencyKey() string {
	defaultKey := fmt.Sprintf("project:%s:repository-initialization:%s", r.ProjectID, r.Name)
	return r.JobConfiguration.IdempotencyKeyOrDefaults(defaultKey)
}

func (r JobRequest) LockKey() string {
	if r.ProjectID == "" {
		return ""
	}
	return "project:" + r.ProjectID
}

// Keys lists the project this job concerns.
func (r JobRequest) Keys() []string {
	return jobenqueue.Keys(nil, r.ProjectID, "")
}

func (r JobRequest) MaxAttempts() int {
	return r.JobConfiguration.MaxAttemptsOrDefaults(1)
}

func (r JobRequest) PayloadBytes() ([]byte, error) {
	return json.Marshal(JobPayload{
		InstallationID: r.InstallationID,
		TemplateID:     r.TemplateID,
		RepositoryName: r.RepositoryName,
		Description:    r.Description,
		Private:        r.Private,
		ProjectID:      r.ProjectID,
		UserID:         r.UserID,
		SetupID:        r.SetupID,
	})
}
