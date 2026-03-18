package usecases_test

import (
	"context"
	"testing"

	"naokiagents/core/application/services"
	"naokiagents/core/application/usecases"
	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/internal/testutil"
	"naokiagents/core/ports"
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

func TestProcessIssue_FullFlow(t *testing.T) {
	explorationJSON := `{"relevant_files":["main.go"],"dependencies":[],"affected_parts":["main"],"observations":["found it"]}`
	synthesisJSON := `{"summary":"bug","root_cause_hypothesis":"err","files_involved":["main.go"],"constraints":[]}`
	planJSON := `{"steps":[{"order":1,"description":"fix","file":"main.go","action":"modify"}],"files_to_modify":["main.go"],"files_to_create":[],"test_strategy":"test"}`
	checkPassJSON := `{"passed":true,"reason":"correct"}`

	llm := testutil.NewMockLLM(
		testutil.MockLLMResponse{Resp: ports.LLMResponse{Content: explorationJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		testutil.MockLLMResponse{Resp: ports.LLMResponse{Content: synthesisJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		testutil.MockLLMResponse{Resp: ports.LLMResponse{Content: planJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		testutil.MockLLMResponse{Resp: ports.LLMResponse{Content: "done", FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		// Verification — 2 isolated checks (file_modified + test_strategy)
		testutil.MockLLMResponse{Resp: ports.LLMResponse{Content: checkPassJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		testutil.MockLLMResponse{Resp: ports.LLMResponse{Content: checkPassJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
	)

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

	pipeline := services.NewPipeline(llm, ws, jq, logger, services.DefaultPhaseConfigs(), nil, 3)
	newTools := func(root string) (ports.ToolProvider, error) { return tools, nil }
	processIssue := usecases.NewProcessIssue(pipeline, jq, ws, tracker, logger, newTools)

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
