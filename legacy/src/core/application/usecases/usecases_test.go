package usecases_test

import (
	"context"
	"testing"

	"naokiagents/core/application/usecases"
	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/internal/testutil"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// --- Tests ---

func TestSyncIssues_EnqueuesNewIssues(t *testing.T) {
	tracker := testutil.NewMockIssueTracker()
	tracker.Issues["ext-1"] = issue.Issue{
		ExternalID:  "ext-1",
		Title:       "Bug 1",
		Description: "Fix it",
		Assignee:    "agent",
		Status:      issue.StatusTodo,
	}
	tracker.Issues["ext-2"] = issue.Issue{
		ExternalID:  "ext-2",
		Title:       "Bug 2",
		Description: "Fix it too",
		Assignee:    "agent",
		Status:      issue.StatusTodo,
	}

	jq := testutil.NewMockJobQueue()
	logger := testutil.NewMockLogger()

	sync := usecases.NewSyncIssues(tracker, jq, logger)
	err := sync.Execute(context.Background(), "agent-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(jq.Jobs) != 2 {
		t.Errorf("expected 2 jobs enqueued, got %d", len(jq.Jobs))
	}
}

func TestSyncIssues_SkipsExistingJobs(t *testing.T) {
	tracker := testutil.NewMockIssueTracker()
	tracker.Issues["ext-1"] = issue.Issue{
		ExternalID:  "ext-1",
		Title:       "Bug",
		Description: "Fix",
		Assignee:    "agent",
		Status:      issue.StatusTodo,
	}

	jq := testutil.NewMockJobQueue()
	existingJob := job.New("existing", "ext-1", 100)
	_ = jq.Enqueue(context.Background(), existingJob)

	logger := testutil.NewMockLogger()

	sync := usecases.NewSyncIssues(tracker, jq, logger)
	_ = sync.Execute(context.Background(), "agent-1")

	// Should still have only 1 job (the existing one)
	if len(jq.Jobs) != 1 {
		t.Errorf("expected 1 job (no duplicate), got %d", len(jq.Jobs))
	}
}

func TestSyncIssues_RequeuesReturnedJobsWhenChanged(t *testing.T) {
	tracker := testutil.NewMockIssueTracker()
	tracker.Issues["ext-1"] = issue.Issue{
		ExternalID:  "ext-1",
		Title:       "Bug",
		Description: "Updated description",
		Assignee:    "agent",
		Status:      issue.StatusTodo,
	}
	tracker.Changed["ext-1"] = true

	jq := testutil.NewMockJobQueue()
	returnedJob := job.New("returned-job", "ext-1", 100)
	_ = returnedJob.Start()
	_ = returnedJob.Return("needs more info")
	_ = jq.Enqueue(context.Background(), returnedJob)

	logger := testutil.NewMockLogger()

	sync := usecases.NewSyncIssues(tracker, jq, logger)
	_ = sync.Execute(context.Background(), "agent-1")

	// The returned job should be requeued (status = pending)
	updated := jq.Jobs["returned-job"]
	if updated.Status != job.StatusPending {
		t.Errorf("expected status pending after requeue, got %s", updated.Status)
	}
}

func TestRetryJob(t *testing.T) {
	jq := testutil.NewMockJobQueue()
	failedJob := job.New("failed-1", "issue-1", 100)
	_ = failedJob.Start()
	_ = failedJob.Fail("boom")
	_ = jq.Enqueue(context.Background(), failedJob)

	logger := testutil.NewMockLogger()
	retry := usecases.NewRetryJob(jq, logger, 3)

	err := retry.Execute(context.Background(), "failed-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	updated := jq.Jobs["failed-1"]
	if updated.Status != job.StatusPending {
		t.Errorf("expected pending after retry, got %s", updated.Status)
	}
	if updated.RetryCount != 1 {
		t.Errorf("expected retry count 1, got %d", updated.RetryCount)
	}
}

func TestCancelJob(t *testing.T) {
	jq := testutil.NewMockJobQueue()
	activeJob := job.New("active-1", "issue-1", 100)
	_ = jq.Enqueue(context.Background(), activeJob)

	logger := testutil.NewMockLogger()
	cancel := usecases.NewCancelJob(jq, logger)

	err := cancel.Execute(context.Background(), "active-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	updated := jq.Jobs["active-1"]
	if updated.Status != job.StatusCancelled {
		t.Errorf("expected cancelled, got %s", updated.Status)
	}
}

// mockResolutionEngine implements output.ResolutionEngine for tests.
type mockResolutionEngine struct {
	result ports.ExecutionResult
	err    error
}

func (m *mockResolutionEngine) Run(_ context.Context, _ *job.Job, _ issue.IssueContext, _ output.ToolProvider) (ports.ExecutionResult, error) {
	return m.result, m.err
}

func TestProcessIssue_FullFlow(t *testing.T) {
	engine := &mockResolutionEngine{
		result: ports.ExecutionResult{
			Status:     job.StatusCompleted,
			TokensUsed: 300,
		},
	}

	tools := testutil.NewMockToolProvider(nil, nil)
	jq := testutil.NewMockJobQueue()
	ws := testutil.NewMockWorkspaceManager()
	tracker := testutil.NewMockIssueTracker()
	tracker.Issues["ext-1"] = issue.Issue{
		ExternalID:  "ext-1",
		Title:       "Fix bug",
		Description: "Short desc",
		Assignee:    "agent",
	}
	logger := testutil.NewMockLogger()

	newTools := func(root string) (output.ToolProvider, error) { return tools, nil }
	processIssue := usecases.NewProcessIssue(engine, jq, ws, tracker, logger, newTools, usecases.EscalationConfig{}, "main")

	j := job.New("job-1", "ext-1", 100)
	_ = j.Start()

	err := processIssue.Execute(context.Background(), j)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if j.Status != job.StatusCompleted {
		t.Errorf("expected completed, got %s", j.Status)
	}
}
