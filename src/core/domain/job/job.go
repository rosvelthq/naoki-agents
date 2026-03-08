package job

import (
	"errors"
	"time"
)

var (
	ErrInvalidTransition = errors.New("invalid status transition")
	ErrTokenBudget       = errors.New("token budget exceeded")
	ErrMaxRetries        = errors.New("max retries exceeded")
	ErrAlreadyTerminal   = errors.New("job is in a terminal state")
	ErrNotRunning        = errors.New("job is not running")
)

type Job struct {
	ID          string
	IssueID     string
	Status      Status
	Phase       Phase
	Priority    int
	Checkpoint  *Checkpoint
	CreatedAt   time.Time
	StartedAt   *time.Time
	CompletedAt *time.Time
	Error       *string
	TokensUsed  int64
	RetryCount  int
}

func New(id, issueID string, priority int) *Job {
	return &Job{
		ID:        id,
		IssueID:   issueID,
		Status:    StatusPending,
		Phase:     PhaseIngestion,
		Priority:  priority,
		CreatedAt: time.Now(),
	}
}

func (j *Job) Start() error {
	if j.Status != StatusPending {
		return ErrInvalidTransition
	}
	j.Status = StatusRunning
	now := time.Now()
	j.StartedAt = &now
	return nil
}

func (j *Job) Complete() error {
	if j.Status != StatusRunning {
		return ErrNotRunning
	}
	j.Status = StatusCompleted
	now := time.Now()
	j.CompletedAt = &now
	return nil
}

func (j *Job) Fail(reason string) error {
	if j.Status != StatusRunning {
		return ErrNotRunning
	}
	j.Status = StatusFailed
	j.Error = &reason
	now := time.Now()
	j.CompletedAt = &now
	return nil
}

func (j *Job) Return(reason string) error {
	if j.Status != StatusRunning {
		return ErrNotRunning
	}
	j.Status = StatusReturned
	j.Error = &reason
	now := time.Now()
	j.CompletedAt = &now
	return nil
}

func (j *Job) Cancel() error {
	if j.Status != StatusPending && j.Status != StatusRunning {
		return ErrInvalidTransition
	}
	j.Status = StatusCancelled
	now := time.Now()
	j.CompletedAt = &now
	return nil
}

func (j *Job) Retry(maxRetries int) error {
	if j.Status != StatusFailed {
		return ErrInvalidTransition
	}
	if j.RetryCount >= maxRetries {
		return ErrMaxRetries
	}
	j.Status = StatusPending
	j.RetryCount++
	j.Error = nil
	j.StartedAt = nil
	j.CompletedAt = nil
	return nil
}

func (j *Job) Requeue() error {
	if j.Status != StatusReturned {
		return ErrInvalidTransition
	}
	j.Status = StatusPending
	j.Error = nil
	j.StartedAt = nil
	j.CompletedAt = nil
	return nil
}

func (j *Job) AdvancePhase() error {
	if j.Status != StatusRunning {
		return ErrNotRunning
	}
	next, ok := j.Phase.Next()
	if !ok {
		return nil // already at last phase
	}
	j.Phase = next
	return nil
}

// ResetToPlanning returns the pipeline to the planning phase for re-iteration
// after a failed verification.
func (j *Job) ResetToPlanning() error {
	if j.Status != StatusRunning {
		return ErrNotRunning
	}
	j.Phase = PhasePlanning
	return nil
}

func (j *Job) AddTokens(n int64, budget int64) error {
	if j.TokensUsed+n > budget {
		return ErrTokenBudget
	}
	j.TokensUsed += n
	return nil
}

func (j *Job) SetCheckpoint(cp Checkpoint) {
	j.Checkpoint = &cp
}
