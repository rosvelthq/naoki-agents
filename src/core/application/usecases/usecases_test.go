package usecases_test

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"naokiagents/core/application/services"
	"naokiagents/core/application/usecases"
	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
)

// --- Mocks (duplicated here since test packages are isolated) ---

type mockLLMResponse struct {
	resp ports.LLMResponse
	err  error
}

type mockLLMClient struct {
	mu        sync.Mutex
	responses []mockLLMResponse
	callIdx   int
}

func (m *mockLLMClient) SendMessage(_ context.Context, _ []ports.LLMMessage, _ []tool.Tool, _ ports.LLMOptions) (ports.LLMResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.callIdx >= len(m.responses) {
		return ports.LLMResponse{Content: "default", FinishReason: ports.FinishStop}, nil
	}
	r := m.responses[m.callIdx]
	m.callIdx++
	return r.resp, r.err
}

type mockToolProvider struct{}

func (m *mockToolProvider) Execute(_ context.Context, _ string, _ json.RawMessage) (ports.ToolResult, error) {
	return ports.ToolResult{Success: true, Output: "ok"}, nil
}
func (m *mockToolProvider) ListTools() []tool.Tool { return nil }

type mockLogger struct{}

func (l *mockLogger) Debug(_ string, _ ...ports.Field) {}
func (l *mockLogger) Info(_ string, _ ...ports.Field)  {}
func (l *mockLogger) Warn(_ string, _ ...ports.Field)  {}
func (l *mockLogger) Error(_ string, _ ...ports.Field) {}
func (l *mockLogger) WithJob(_ string) ports.Logger    { return l }
func (l *mockLogger) WithPhase(_ job.Phase) ports.Logger { return l }

type mockJobQueue struct {
	mu    sync.Mutex
	jobs  map[string]*job.Job
	queue []*job.Job
}

func newMockJobQueue() *mockJobQueue {
	return &mockJobQueue{jobs: make(map[string]*job.Job)}
}

func (q *mockJobQueue) Enqueue(_ context.Context, j *job.Job) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.jobs[j.ID] = j
	q.queue = append(q.queue, j)
	return nil
}

func (q *mockJobQueue) Dequeue(_ context.Context) (*job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.queue) == 0 {
		return nil, nil
	}
	j := q.queue[0]
	q.queue = q.queue[1:]
	return j, nil
}

func (q *mockJobQueue) Update(_ context.Context, j *job.Job) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.jobs[j.ID] = j
	return nil
}

func (q *mockJobQueue) GetByID(_ context.Context, id string) (*job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.jobs[id], nil
}

func (q *mockJobQueue) GetByIssueID(_ context.Context, issueID string) (*job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.jobs {
		if j.IssueID == issueID {
			return j, nil
		}
	}
	return nil, nil
}

func (q *mockJobQueue) ListActive(_ context.Context) ([]*job.Job, error) {
	return nil, nil
}

type mockIssueTracker struct {
	issues  map[string]issue.Issue
	changed map[string]bool
}

func newMockIssueTracker() *mockIssueTracker {
	return &mockIssueTracker{
		issues:  make(map[string]issue.Issue),
		changed: make(map[string]bool),
	}
}

func (t *mockIssueTracker) FetchAssignedIssues(_ context.Context, _ string) ([]issue.Issue, error) {
	var all []issue.Issue
	for _, iss := range t.issues {
		all = append(all, iss)
	}
	return all, nil
}

func (t *mockIssueTracker) GetIssue(_ context.Context, id string) (issue.Issue, error) {
	return t.issues[id], nil
}

func (t *mockIssueTracker) AddComment(_ context.Context, _ string, _ string) error { return nil }

func (t *mockIssueTracker) HasChanged(_ context.Context, id string, _ time.Time) (bool, error) {
	return t.changed[id], nil
}

type mockWorkspaceManager struct{}

func (w *mockWorkspaceManager) CreateWorktree(_ context.Context, id string, _ string) (string, error) {
	return "/tmp/" + id, nil
}
func (w *mockWorkspaceManager) CleanupWorktree(_ context.Context, _ string) error { return nil }
func (w *mockWorkspaceManager) CreatePR(_ context.Context, _ string, _ string, _ string) (string, error) {
	return "https://github.com/test/pull/1", nil
}
func (w *mockWorkspaceManager) CommitChanges(_ context.Context, _ string, _ string) error {
	return nil
}

// --- Tests ---

func TestSyncIssues_EnqueuesNewIssues(t *testing.T) {
	tracker := newMockIssueTracker()
	tracker.issues["ext-1"] = issue.Issue{
		ExternalID:  "ext-1",
		Title:       "Bug 1",
		Description: "Fix it",
		Assignee:    "agent",
		Status:      issue.StatusTodo,
	}
	tracker.issues["ext-2"] = issue.Issue{
		ExternalID:  "ext-2",
		Title:       "Bug 2",
		Description: "Fix it too",
		Assignee:    "agent",
		Status:      issue.StatusTodo,
	}

	jq := newMockJobQueue()
	logger := &mockLogger{}

	sync := usecases.NewSyncIssues(tracker, jq, logger)
	err := sync.Execute(context.Background(), "agent-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(jq.jobs) != 2 {
		t.Errorf("expected 2 jobs enqueued, got %d", len(jq.jobs))
	}
}

func TestSyncIssues_SkipsExistingJobs(t *testing.T) {
	tracker := newMockIssueTracker()
	tracker.issues["ext-1"] = issue.Issue{
		ExternalID:  "ext-1",
		Title:       "Bug",
		Description: "Fix",
		Assignee:    "agent",
		Status:      issue.StatusTodo,
	}

	jq := newMockJobQueue()
	existingJob := job.New("existing", "ext-1", 100)
	_ = jq.Enqueue(context.Background(), existingJob)

	logger := &mockLogger{}

	sync := usecases.NewSyncIssues(tracker, jq, logger)
	_ = sync.Execute(context.Background(), "agent-1")

	// Should still have only 1 job (the existing one)
	if len(jq.jobs) != 1 {
		t.Errorf("expected 1 job (no duplicate), got %d", len(jq.jobs))
	}
}

func TestSyncIssues_RequeuesReturnedJobsWhenChanged(t *testing.T) {
	tracker := newMockIssueTracker()
	tracker.issues["ext-1"] = issue.Issue{
		ExternalID:  "ext-1",
		Title:       "Bug",
		Description: "Updated description",
		Assignee:    "agent",
		Status:      issue.StatusTodo,
	}
	tracker.changed["ext-1"] = true

	jq := newMockJobQueue()
	returnedJob := job.New("returned-job", "ext-1", 100)
	_ = returnedJob.Start()
	_ = returnedJob.Return("needs more info")
	_ = jq.Enqueue(context.Background(), returnedJob)

	logger := &mockLogger{}

	sync := usecases.NewSyncIssues(tracker, jq, logger)
	_ = sync.Execute(context.Background(), "agent-1")

	// The returned job should be requeued (status = pending)
	updated := jq.jobs["returned-job"]
	if updated.Status != job.StatusPending {
		t.Errorf("expected status pending after requeue, got %s", updated.Status)
	}
}

func TestRetryJob(t *testing.T) {
	jq := newMockJobQueue()
	failedJob := job.New("failed-1", "issue-1", 100)
	_ = failedJob.Start()
	_ = failedJob.Fail("boom")
	_ = jq.Enqueue(context.Background(), failedJob)

	logger := &mockLogger{}
	retry := usecases.NewRetryJob(jq, logger, 3)

	err := retry.Execute(context.Background(), "failed-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	updated := jq.jobs["failed-1"]
	if updated.Status != job.StatusPending {
		t.Errorf("expected pending after retry, got %s", updated.Status)
	}
	if updated.RetryCount != 1 {
		t.Errorf("expected retry count 1, got %d", updated.RetryCount)
	}
}

func TestCancelJob(t *testing.T) {
	jq := newMockJobQueue()
	activeJob := job.New("active-1", "issue-1", 100)
	_ = jq.Enqueue(context.Background(), activeJob)

	logger := &mockLogger{}
	cancel := usecases.NewCancelJob(jq, logger)

	err := cancel.Execute(context.Background(), "active-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	updated := jq.jobs["active-1"]
	if updated.Status != job.StatusCancelled {
		t.Errorf("expected cancelled, got %s", updated.Status)
	}
}

func TestProcessIssue_FullFlow(t *testing.T) {
	explorationJSON := `{"relevant_files":["main.go"],"dependencies":[],"affected_parts":["main"],"observations":["found it"]}`
	synthesisJSON := `{"summary":"bug","root_cause_hypothesis":"err","files_involved":["main.go"],"constraints":[]}`
	planJSON := `{"steps":[{"order":1,"description":"fix","file":"main.go","action":"modify"}],"files_to_modify":["main.go"],"files_to_create":[],"test_strategy":"test"}`
	verificationJSON := `{"passed":true,"issues":[],"suggestions":[]}`

	llm := &mockLLMClient{responses: []mockLLMResponse{
		{resp: ports.LLMResponse{Content: explorationJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		{resp: ports.LLMResponse{Content: synthesisJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		{resp: ports.LLMResponse{Content: planJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		{resp: ports.LLMResponse{Content: "done", FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
		{resp: ports.LLMResponse{Content: verificationJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 50}}},
	}}

	tools := &mockToolProvider{}
	jq := newMockJobQueue()
	ws := &mockWorkspaceManager{}
	tracker := newMockIssueTracker()
	tracker.issues["ext-1"] = issue.Issue{
		ExternalID:  "ext-1",
		Title:       "Fix bug",
		Description: "Short desc",
		Assignee:    "agent",
	}
	logger := &mockLogger{}

	pipeline := services.NewPipeline(llm, tools, ws, jq, logger, services.DefaultPhaseConfigs(), nil, 3)
	processIssue := usecases.NewProcessIssue(pipeline, jq, ws, tracker, logger)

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
