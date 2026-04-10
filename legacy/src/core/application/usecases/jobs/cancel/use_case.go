package cancel

import (
	"context"
	"fmt"

	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

type CancelJob struct {
	jobQueue output.JobQueue
	logger   output.Logger
}

func NewCancelJob(jobQueue output.JobQueue, logger output.Logger) *CancelJob {
	return &CancelJob{jobQueue: jobQueue, logger: logger}
}

func (uc *CancelJob) Execute(ctx context.Context, jobID string) error {
	j, err := uc.jobQueue.GetByID(ctx, jobID)
	if err != nil {
		return fmt.Errorf("get job: %w", err)
	}
	if j == nil {
		return fmt.Errorf("job %s not found", jobID)
	}

	if err := j.Cancel(); err != nil {
		return fmt.Errorf("cancel job: %w", err)
	}

	if err := uc.jobQueue.Update(ctx, j); err != nil {
		return fmt.Errorf("update job: %w", err)
	}

	uc.logger.Info("job cancelled", ports.F("job_id", jobID))

	return nil
}
