package output

import (
	"context"
	"time"

	"naokiagents/core/domain/job"
)

type JobQueue interface {
	Enqueue(ctx context.Context, j *job.Job) error
	Dequeue(ctx context.Context) (*job.Job, error)
	Update(ctx context.Context, j *job.Job) error
	GetByID(ctx context.Context, id string) (*job.Job, error)
	GetByIssueID(ctx context.Context, issueID string) (*job.Job, error)
	GetByIssueIDAndProject(ctx context.Context, issueID, projectID string) (*job.Job, error)
	ListByIssueID(ctx context.Context, issueID string) ([]*job.Job, error)
	ListActive(ctx context.Context) ([]*job.Job, error)
	ListSubJobs(ctx context.Context, parentJobID string) ([]*job.Job, error)
	ReclaimStale(ctx context.Context, threshold time.Duration) ([]string, error)
	Heartbeat(ctx context.Context, jobID string) error
}
