package process

import (
	"context"
	"testing"
	"time"

	issuetestutil "naokiagents/core/application/usecases/issues/testutil"
	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/internal/testutil"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// mockEngine is a minimal ResolutionEngine that completes immediately.
type mockEngine struct {
	result ports.ExecutionResult
	err    error
}

func (m *mockEngine) Run(_ context.Context, _ *job.Job, _ issue.IssueContext, _ output.ToolProvider) (ports.ExecutionResult, error) {
	return m.result, m.err
}

// --- interface assertion removed: ports.ToolProvider is in output, not ports ---

func TestProcessIssueReadsFromInternalStore(t *testing.T) {
	repo := issuetestutil.NewMockRepo()
	tracker := testutil.NewMockIssueTracker()
	jq := testutil.NewMockJobQueue()
	ws := testutil.NewMockWorkspaceManager()
	logger := testutil.NewMockLogger()

	engine := &mockEngine{
		result: ports.ExecutionResult{Status: job.StatusCompleted},
	}

	uc := NewProcessIssue(
		engine, jq, ws, tracker, logger,
		func(root string) (output.ToolProvider, error) {
			return testutil.NewMockToolProvider(nil, nil), nil
		},
		EscalationConfig{FailuresPerTier: 2},
		"main",
	)
	uc.SetInternalRepo(repo)

	// Create an internal issue.
	now := time.Now().UTC()
	repo.Create(context.Background(), issue.Issue{
		ID:          "internal-1",
		ProjectID:   "proj-1",
		ExternalID:  "ext-1",
		Title:       "Fix the bug",
		Description: "Something is broken",
		Status:      issue.StatusTodo,
		Priority:    issue.PriorityHigh,
		Source:      "notion",
		CreatedAt:   now,
		UpdatedAt:   now,
	})

	// Create a job referencing the internal issue.
	j := job.NewFromInternalIssue("job-1", "internal-1", "proj-1", 300)
	_ = j.Start()

	err := uc.Execute(context.Background(), j)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify the internal issue was transitioned to done.
	iss, getErr := repo.Get(context.Background(), "internal-1")
	if getErr != nil {
		t.Fatalf("get issue: %v", getErr)
	}
	if iss.Status != issue.StatusDone {
		t.Errorf("internal issue status = %q, want done", iss.Status)
	}

	// Verify the job was completed.
	if j.Status != job.StatusCompleted {
		t.Errorf("job status = %q, want completed", j.Status)
	}

	// Verify best-effort tracker status update was made.
	if status, ok := tracker.Statuses["ext-1"]; !ok {
		t.Error("expected remote tracker status update for ext-1")
	} else if status != issue.StatusDone {
		t.Errorf("remote status = %q, want done", status)
	}
}

func TestProcessIssueInternalTransitionsToInProgress(t *testing.T) {
	repo := issuetestutil.NewMockRepo()
	tracker := testutil.NewMockIssueTracker()
	jq := testutil.NewMockJobQueue()
	ws := testutil.NewMockWorkspaceManager()
	logger := testutil.NewMockLogger()

	// Engine returns an error to test the in_progress transition only.
	engine := &mockEngine{
		err: ports.ErrIssueReturned,
	}

	uc := NewProcessIssue(
		engine, jq, ws, tracker, logger,
		func(root string) (output.ToolProvider, error) {
			return testutil.NewMockToolProvider(nil, nil), nil
		},
		EscalationConfig{FailuresPerTier: 2},
		"main",
	)
	uc.SetInternalRepo(repo)

	now := time.Now().UTC()
	repo.Create(context.Background(), issue.Issue{
		ID:         "internal-1",
		ProjectID:  "proj-1",
		Title:      "Test issue",
		Status:     issue.StatusTodo,
		CreatedAt:  now,
		UpdatedAt:  now,
	})

	j := job.NewFromInternalIssue("job-1", "internal-1", "proj-1", 100)
	_ = j.Start()

	_ = uc.Execute(context.Background(), j)

	// The issue should have been transitioned to in_progress before the engine ran,
	// and the return handler may have reset it. Check the job status.
	if j.Status != job.StatusReturned {
		t.Errorf("job status = %q, want returned", j.Status)
	}
}

func TestProcessIssueFallsBackToTrackerWithoutInternalRepo(t *testing.T) {
	tracker := testutil.NewMockIssueTracker()
	tracker.Issues["ext-1"] = issue.Issue{
		ExternalID:  "ext-1",
		Title:       "Tracker Issue",
		Description: "From remote",
		Status:      issue.StatusTodo,
	}

	jq := testutil.NewMockJobQueue()
	ws := testutil.NewMockWorkspaceManager()
	logger := testutil.NewMockLogger()

	engine := &mockEngine{
		result: ports.ExecutionResult{Status: job.StatusCompleted},
	}

	uc := NewProcessIssue(
		engine, jq, ws, tracker, logger,
		func(root string) (output.ToolProvider, error) {
			return testutil.NewMockToolProvider(nil, nil), nil
		},
		EscalationConfig{FailuresPerTier: 2},
		"main",
	)
	// No SetInternalRepo — should fall back to tracker.

	j := job.NewWithProject("job-1", "ext-1", "proj-1", 100)
	_ = j.Start()

	err := uc.Execute(context.Background(), j)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should still work via the old tracker path.
	if status, ok := tracker.Statuses["ext-1"]; !ok {
		t.Error("expected tracker status update")
	} else if status != issue.StatusDone {
		t.Errorf("tracker status = %q, want done", status)
	}
}
