package redrive

import (
	"context"
	"errors"
	"fmt"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/job"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

// ErrNotRedriveable is returned when the job exists but is not in a
// terminal FAILED state.
var ErrNotRedriveable = errors.New("redrive: job is not in a redriveable state (status is not FAILED)")

// ErrUnworkableNoForce is returned when an UNWORKABLE row is targeted
// without Force=true.
var ErrUnworkableNoForce = errors.New("redrive: UNWORKABLE jobs require Force=true to redrive")

// UseCase requeues a terminal FAILED job.
type UseCase struct {
	queue  output.JobQueue
	logger output.Logger
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase constructs the use case. A nil logger falls back to slog.Default.
func NewUseCase(queue output.JobQueue, logger output.Logger) *UseCase {
	if logger == nil {
		logger = output.Discard
	}
	return &UseCase{queue: queue, logger: logger}
}

// Execute loads the job, validates state, and requeues it.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.JobID == "" {
		return Response{}, fmt.Errorf("redrive: job_id is required")
	}

	j, err := u.queue.GetByID(ctx, cmd.JobID)
	if err != nil {
		return Response{}, fmt.Errorf("redrive: get job: %w", err)
	}
	if j == nil {
		return Response{}, fmt.Errorf("redrive: job not found: %s", cmd.JobID)
	}

	if j.Status == job.StatusUnworkable {
		if !cmd.Force {
			return Response{}, ErrUnworkableNoForce
		}
		// Force overrides UNWORKABLE — still require completed_at to be set.
		if j.FinishedAt == nil {
			return Response{}, ErrNotRedriveable
		}
	} else if !job.Redriveable(*j) {
		return Response{}, ErrNotRedriveable
	}

	if err := u.queue.Redrive(ctx, cmd.JobID, cmd.ResetAttempt, cmd.IncrementRetryCount); err != nil {
		return Response{}, fmt.Errorf("redrive: %w", err)
	}

	u.logger.Log(domainlog.NewInfo("job redriven", domainlog.Fields(
		"job_id", cmd.JobID,
		"kind", string(j.Kind),
		"reset_attempt", cmd.ResetAttempt,
		"force", cmd.Force,
	)))
	return Response{}, nil
}
