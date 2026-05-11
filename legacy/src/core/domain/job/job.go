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
	ErrCannotEscalate    = errors.New("job is already at maximum complexity tier")
)

type ReturnContext struct {
	Phase          Phase
	AttemptedSteps []string
	BlockingIssue  string
	Suggestions    []string
}

type Job struct {
	ID              string
	IssueID         string // external issue ID (tracker-specific, e.g. Notion page ID)
	InternalIssueID string // internal tracker issue ID (hex ID from internal_issues table)
	ProjectID       string
	Status          Status
	Phase           Phase
	Priority        int
	Checkpoint      *Checkpoint
	CreatedAt       time.Time
	StartedAt       *time.Time
	CompletedAt     *time.Time
	Error           *string
	TokensUsed      int64
	RetryCount      int

	ComplexityTier  ComplexityTier
	EscalationCount int
	FailureCount    int
	ReturnCtx       *ReturnContext

	// Multi-repo support
	RepositoryIDs []string // Selected repository IDs (cached from LLM selection)
	ParentJobID   *string  // Non-nil for sub-jobs created by ticket splitting
}

func New(id, issueID string, priority int) *Job {
	return &Job{
		ID:             id,
		IssueID:        issueID,
		Status:         StatusPending,
		Phase:          PhaseIngestion,
		Priority:       priority,
		CreatedAt:      time.Now(),
		ComplexityTier: ComplexitySimple,
	}
}

func NewWithProject(id, issueID, projectID string, priority int) *Job {
	return &Job{
		ID:             id,
		IssueID:        issueID,
		ProjectID:      projectID,
		Status:         StatusPending,
		Phase:          PhaseIngestion,
		Priority:       priority,
		CreatedAt:      time.Now(),
		ComplexityTier: ComplexitySimple,
	}
}

// NewFromInternalIssue creates a job that references an internal tracker issue.
// The IssueID is set to the internal issue ID for backward compatibility with
// code that uses j.IssueID. InternalIssueID is also set for explicit lookups.
func NewFromInternalIssue(id, internalIssueID, projectID string, priority int) *Job {
	return &Job{
		ID:              id,
		IssueID:         internalIssueID,
		InternalIssueID: internalIssueID,
		ProjectID:       projectID,
		Status:          StatusPending,
		Phase:           PhaseIngestion,
		Priority:        priority,
		CreatedAt:       time.Now(),
		ComplexityTier:  ComplexitySimple,
	}
}

// NewSubJob creates a child job bound to a specific repository.
func NewSubJob(id, issueID, projectID, parentJobID, repoID string, priority int) *Job {
	return &Job{
		ID:             id,
		IssueID:        issueID,
		ProjectID:      projectID,
		Status:         StatusPending,
		Phase:          PhaseIngestion,
		Priority:       priority,
		CreatedAt:      time.Now(),
		ComplexityTier: ComplexitySimple,
		ParentJobID:    &parentJobID,
		RepositoryIDs:  []string{repoID},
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

func (j *Job) Escalate() error {
	next, ok := j.ComplexityTier.Next()
	if !ok {
		return ErrCannotEscalate
	}
	j.ComplexityTier = next
	j.EscalationCount++
	return nil
}

func (j *Job) SetComplexityTier(tier ComplexityTier) {
	j.ComplexityTier = tier
}

func (j *Job) SetReturnContext(ctx ReturnContext) {
	j.ReturnCtx = &ctx
}

func (j *Job) IncrementFailure() {
	j.FailureCount++
}

func (j *Job) ResetFailureCount() {
	j.FailureCount = 0
}

func (j *Job) ShouldEscalate(failuresPerTier int) bool {
	return j.FailureCount >= failuresPerTier && j.ComplexityTier.CanEscalate()
}
