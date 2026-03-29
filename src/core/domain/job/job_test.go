package job_test

import (
	"errors"
	"testing"

	"naokiagents/core/domain/job"
)

func TestNewJob(t *testing.T) {
	j := job.New("j-1", "issue-1", 100)
	if j.Status != job.StatusPending {
		t.Errorf("new job status = %s, want pending", j.Status)
	}
	if j.Phase != job.PhaseIngestion {
		t.Errorf("new job phase = %s, want ingestion", j.Phase)
	}
	if j.RetryCount != 0 {
		t.Errorf("new job retry count = %d, want 0", j.RetryCount)
	}
}

func TestJobStartTransition(t *testing.T) {
	j := job.New("j-1", "issue-1", 0)
	if err := j.Start(); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if j.Status != job.StatusRunning {
		t.Errorf("status = %s, want running", j.Status)
	}
	if j.StartedAt == nil {
		t.Error("StartedAt should be set")
	}
}

func TestJobStartFromNonPending(t *testing.T) {
	j := job.New("j-1", "issue-1", 0)
	_ = j.Start()

	if err := j.Start(); !errors.Is(err, job.ErrInvalidTransition) {
		t.Errorf("Start() from running should fail, got %v", err)
	}
}

func TestJobCompleteTransition(t *testing.T) {
	j := job.New("j-1", "issue-1", 0)
	_ = j.Start()

	if err := j.Complete(); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if j.Status != job.StatusCompleted {
		t.Errorf("status = %s, want completed", j.Status)
	}
	if j.CompletedAt == nil {
		t.Error("CompletedAt should be set")
	}
}

func TestJobFailTransition(t *testing.T) {
	j := job.New("j-1", "issue-1", 0)
	_ = j.Start()

	if err := j.Fail("something broke"); err != nil {
		t.Fatalf("Fail() error = %v", err)
	}
	if j.Status != job.StatusFailed {
		t.Errorf("status = %s, want failed", j.Status)
	}
	if j.Error == nil || *j.Error != "something broke" {
		t.Error("Error should be set")
	}
}

func TestJobReturnTransition(t *testing.T) {
	j := job.New("j-1", "issue-1", 0)
	_ = j.Start()

	if err := j.Return("ambiguous issue"); err != nil {
		t.Fatalf("Return() error = %v", err)
	}
	if j.Status != job.StatusReturned {
		t.Errorf("status = %s, want returned", j.Status)
	}
}

func TestJobCancelFromPending(t *testing.T) {
	j := job.New("j-1", "issue-1", 0)
	if err := j.Cancel(); err != nil {
		t.Fatalf("Cancel() from pending error = %v", err)
	}
	if j.Status != job.StatusCancelled {
		t.Errorf("status = %s, want cancelled", j.Status)
	}
}

func TestJobCancelFromRunning(t *testing.T) {
	j := job.New("j-1", "issue-1", 0)
	_ = j.Start()

	if err := j.Cancel(); err != nil {
		t.Fatalf("Cancel() from running error = %v", err)
	}
	if j.Status != job.StatusCancelled {
		t.Errorf("status = %s, want cancelled", j.Status)
	}
}

func TestJobCancelFromTerminal(t *testing.T) {
	j := job.New("j-1", "issue-1", 0)
	_ = j.Start()
	_ = j.Complete()

	if err := j.Cancel(); !errors.Is(err, job.ErrInvalidTransition) {
		t.Errorf("Cancel() from completed should fail, got %v", err)
	}
}

func TestJobRetry(t *testing.T) {
	j := job.New("j-1", "issue-1", 0)
	_ = j.Start()
	_ = j.Fail("error")

	if err := j.Retry(3); err != nil {
		t.Fatalf("Retry() error = %v", err)
	}
	if j.Status != job.StatusPending {
		t.Errorf("status = %s, want pending", j.Status)
	}
	if j.RetryCount != 1 {
		t.Errorf("retry count = %d, want 1", j.RetryCount)
	}
}

func TestJobRetryExceedsMax(t *testing.T) {
	j := job.New("j-1", "issue-1", 0)

	for i := 0; i < 3; i++ {
		_ = j.Start()
		_ = j.Fail("error")
		_ = j.Retry(3)
	}

	// Now at retry count 3
	_ = j.Start()
	_ = j.Fail("error again")

	if err := j.Retry(3); !errors.Is(err, job.ErrMaxRetries) {
		t.Errorf("Retry() at max should return ErrMaxRetries, got %v", err)
	}
}

func TestJobRequeue(t *testing.T) {
	j := job.New("j-1", "issue-1", 0)
	_ = j.Start()
	_ = j.Return("ambiguous")

	if err := j.Requeue(); err != nil {
		t.Fatalf("Requeue() error = %v", err)
	}
	if j.Status != job.StatusPending {
		t.Errorf("status = %s, want pending", j.Status)
	}
}

func TestJobRequeueFromNonReturned(t *testing.T) {
	j := job.New("j-1", "issue-1", 0)
	if err := j.Requeue(); !errors.Is(err, job.ErrInvalidTransition) {
		t.Errorf("Requeue() from pending should fail, got %v", err)
	}
}

func TestJobAdvancePhase(t *testing.T) {
	j := job.New("j-1", "issue-1", 0)
	_ = j.Start()

	phases := []job.Phase{
		job.PhaseExploration,
		job.PhaseSynthesis,
		job.PhasePlanning,
		job.PhaseImplementation,
		job.PhaseVerification,
	}

	for _, expected := range phases {
		if err := j.AdvancePhase(); err != nil {
			t.Fatalf("AdvancePhase() error = %v", err)
		}
		if j.Phase != expected {
			t.Errorf("phase = %s, want %s", j.Phase, expected)
		}
	}

	// Advancing past last phase is a no-op
	if err := j.AdvancePhase(); err != nil {
		t.Fatalf("AdvancePhase() at end error = %v", err)
	}
	if j.Phase != job.PhaseVerification {
		t.Errorf("phase should stay at verification, got %s", j.Phase)
	}
}

func TestJobAdvancePhaseNotRunning(t *testing.T) {
	j := job.New("j-1", "issue-1", 0)
	if err := j.AdvancePhase(); !errors.Is(err, job.ErrNotRunning) {
		t.Errorf("AdvancePhase() from pending should fail, got %v", err)
	}
}

func TestJobResetToPlanning(t *testing.T) {
	j := job.New("j-1", "issue-1", 0)
	_ = j.Start()
	j.Phase = job.PhaseVerification

	if err := j.ResetToPlanning(); err != nil {
		t.Fatalf("ResetToPlanning() error = %v", err)
	}
	if j.Phase != job.PhasePlanning {
		t.Errorf("phase = %s, want planning", j.Phase)
	}
}

func TestJobTokenBudget(t *testing.T) {
	j := job.New("j-1", "issue-1", 0)

	if err := j.AddTokens(500, 1000); err != nil {
		t.Fatalf("AddTokens() error = %v", err)
	}
	if j.TokensUsed != 500 {
		t.Errorf("tokens = %d, want 500", j.TokensUsed)
	}

	if err := j.AddTokens(500, 1000); err != nil {
		t.Fatalf("AddTokens() error = %v", err)
	}

	if err := j.AddTokens(1, 1000); !errors.Is(err, job.ErrTokenBudget) {
		t.Errorf("AddTokens() over budget should fail, got %v", err)
	}
}

func TestJobEscalation(t *testing.T) {
	j := job.New("j-1", "issue-1", 0)
	if j.ComplexityTier != job.ComplexitySimple {
		t.Errorf("initial complexity = %s, want simple", j.ComplexityTier)
	}

	if err := j.Escalate(); err != nil {
		t.Fatalf("Escalate() error = %v", err)
	}
	if j.ComplexityTier != job.ComplexityStandard {
		t.Errorf("complexity = %s, want standard", j.ComplexityTier)
	}
	if j.EscalationCount != 1 {
		t.Errorf("escalation count = %d, want 1", j.EscalationCount)
	}

	if err := j.Escalate(); err != nil {
		t.Fatalf("Escalate() error = %v", err)
	}
	if j.ComplexityTier != job.ComplexityComplex {
		t.Errorf("complexity = %s, want complex", j.ComplexityTier)
	}
	if j.EscalationCount != 2 {
		t.Errorf("escalation count = %d, want 2", j.EscalationCount)
	}

	if err := j.Escalate(); !errors.Is(err, job.ErrCannotEscalate) {
		t.Errorf("Escalate() at max should return ErrCannotEscalate, got %v", err)
	}
}

func TestJobFailureCountTracking(t *testing.T) {
	j := job.New("j-1", "issue-1", 0)
	if j.FailureCount != 0 {
		t.Errorf("initial failure count = %d, want 0", j.FailureCount)
	}

	j.IncrementFailure()
	if j.FailureCount != 1 {
		t.Errorf("failure count = %d, want 1", j.FailureCount)
	}

	j.IncrementFailure()
	if j.FailureCount != 2 {
		t.Errorf("failure count = %d, want 2", j.FailureCount)
	}

	j.ResetFailureCount()
	if j.FailureCount != 0 {
		t.Errorf("failure count after reset = %d, want 0", j.FailureCount)
	}
}

func TestJobShouldEscalate(t *testing.T) {
	j := job.New("j-1", "issue-1", 0)
	failuresPerTier := 2

	if j.ShouldEscalate(failuresPerTier) {
		t.Error("should not escalate with 0 failures")
	}

	j.IncrementFailure()
	if j.ShouldEscalate(failuresPerTier) {
		t.Error("should not escalate with 1 failure (threshold 2)")
	}

	j.IncrementFailure()
	if !j.ShouldEscalate(failuresPerTier) {
		t.Error("should escalate with 2 failures at threshold 2")
	}

	_ = j.Escalate()
	_ = j.Escalate()
	j.IncrementFailure()
	j.IncrementFailure()
	if j.ShouldEscalate(failuresPerTier) {
		t.Error("should not escalate when already at complex tier")
	}
}

func TestJobReturnContext(t *testing.T) {
	j := job.New("j-1", "issue-1", 0)
	if j.ReturnCtx != nil {
		t.Error("initial return context should be nil")
	}

	ctx := job.ReturnContext{
		Phase:          job.PhaseIngestion,
		AttemptedSteps: []string{"step1", "step2"},
		BlockingIssue:  "Cannot understand the issue",
		Suggestions:    []string{"Add more details", "Provide examples"},
	}
	j.SetReturnContext(ctx)

	if j.ReturnCtx == nil {
		t.Fatal("return context should be set")
	}
	if j.ReturnCtx.Phase != job.PhaseIngestion {
		t.Errorf("phase = %s, want ingestion", j.ReturnCtx.Phase)
	}
	if len(j.ReturnCtx.Suggestions) != 2 {
		t.Errorf("suggestions count = %d, want 2", len(j.ReturnCtx.Suggestions))
	}
}
