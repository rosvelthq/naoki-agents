package gitsyncbase

import (
	"encoding/json"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/jobenqueue"
	"naokiagents/service/core/domain/job"
)

// JobPayload is the JSON body for GIT_SYNC_BASE.
type JobPayload struct {
	TicketID      string `json:"ticket_id"`
	EnvironmentID string `json:"environment_id,omitempty"`
	BaseBranch    string `json:"base_branch,omitempty"`
	HeadBranch    string `json:"head_branch,omitempty"`
	PublishAfter  bool   `json:"publish_after,omitempty"`
}

// JobRequest enqueues a boot → merge origin/<base> → close job for a ticket.
type JobRequest struct {
	jobenqueue.JobConfiguration
	TicketID      string
	EnvironmentID string
	ProjectID     string
	BaseBranch    string
	HeadBranch    string
	PublishAfter  bool
}

var (
	_ interfaces.JobEnqueueRequest = JobRequest{}
	_ interfaces.JobEnqueueLockKey = JobRequest{}
	_ interfaces.JobEnqueueKeys    = JobRequest{}
)

func (JobRequest) Kind() job.Kind { return job.KindGitSyncBase }

func (r JobRequest) IdempotencyKey() string {
	defaultKey := fmt.Sprintf("git-sync-base:%s", r.TicketID)
	// Publish-after has different work to do after sync, so it cannot share an
	// active manual sync job even though the project lock serializes both jobs.
	if r.PublishAfter {
		defaultKey += ":publish"
	}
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
	return json.Marshal(JobPayload{
		TicketID:      r.TicketID,
		EnvironmentID: r.EnvironmentID,
		BaseBranch:    r.BaseBranch,
		HeadBranch:    r.HeadBranch,
		PublishAfter:  r.PublishAfter,
	})
}

// Unmarshal decodes a GIT_SYNC_BASE payload (worker decode owner).
func Unmarshal(raw []byte) (JobPayload, error) {
	var p JobPayload
	err := json.Unmarshal(raw, &p)
	return p, err
}
