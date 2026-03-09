package usecases

import (
	"context"
	"fmt"

	"naokiagents/core/ports"
)

// CancelJob cancels a pending or running job.
type CancelJob struct {
	queue  ports.JobQueue
	logger ports.Logger
}

// NewCancelJob creates a new CancelJob use case.
func NewCancelJob(queue ports.JobQueue, logger ports.Logger) *CancelJob {
	return &CancelJob{
		queue:  queue,
		logger: logger,
	}
}

// Execute cancels a job by ID.
func (c *CancelJob) Execute(ctx context.Context, jobID string) error {
	j, err := c.queue.GetByID(ctx, jobID)
	if err != nil {
		return fmt.Errorf("get job: %w", err)
	}
	if j == nil {
		return fmt.Errorf("job %s not found", jobID)
	}

	if err := j.Cancel(); err != nil {
		return fmt.Errorf("cancel job: %w", err)
	}

	if err := c.queue.Update(ctx, j); err != nil {
		return fmt.Errorf("update job: %w", err)
	}

	c.logger.Info("job cancelled", ports.F("job_id", jobID))

	return nil
}
