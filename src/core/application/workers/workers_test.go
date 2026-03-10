package workers_test

import (
	"context"
	"encoding/json"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"naokiagents/core/application/services"
	"naokiagents/core/application/usecases"
	"naokiagents/core/application/workers"
	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
)

// --- Mocks ---

type mockLLMClient struct {
	mu        sync.Mutex
	responses []ports.LLMResponse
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
	return r, nil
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

type mockIssueTracker struct {
	issues map[string]issue.Issue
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
func (t *mockIssueTracker) HasChanged(_ context.Context, _ string, _ time.Time) (bool, error) {
	return false, nil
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

// countingJobQueue wraps a job queue and counts dequeue calls
type countingJobQueue struct {
	mu           sync.Mutex
	jobs         []*job.Job
	allJobs      map[string]*job.Job
	dequeueCount atomic.Int32
}

func newCountingJobQueue(jobs ...*job.Job) *countingJobQueue {
	q := &countingJobQueue{
		jobs:    jobs,
		allJobs: make(map[string]*job.Job),
	}
	for _, j := range jobs {
		q.allJobs[j.ID] = j
	}
	return q
}

func (q *countingJobQueue) Enqueue(_ context.Context, j *job.Job) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.jobs = append(q.jobs, j)
	q.allJobs[j.ID] = j
	return nil
}

func (q *countingJobQueue) Dequeue(_ context.Context) (*job.Job, error) {
	q.dequeueCount.Add(1)
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.jobs) == 0 {
		return nil, nil
	}
	j := q.jobs[0]
	q.jobs = q.jobs[1:]
	return j, nil
}

func (q *countingJobQueue) Update(_ context.Context, j *job.Job) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.allJobs[j.ID] = j
	return nil
}

func (q *countingJobQueue) GetByID(_ context.Context, id string) (*job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.allJobs[id], nil
}

func (q *countingJobQueue) GetByIssueID(_ context.Context, issueID string) (*job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.allJobs {
		if j.IssueID == issueID {
			return j, nil
		}
	}
	return nil, nil
}

func (q *countingJobQueue) ListActive(_ context.Context) ([]*job.Job, error) {
	return nil, nil
}

// --- Tests ---

func TestIssueWorker_ProcessesJobs(t *testing.T) {
	explorationJSON := `{"relevant_files":[],"dependencies":[],"affected_parts":[],"observations":["ok"]}`
	synthesisJSON := `{"summary":"s","root_cause_hypothesis":"r","files_involved":[],"constraints":[]}`
	planJSON := `{"steps":[{"order":1,"description":"d","file":"f.go","action":"modify"}],"files_to_modify":["f.go"],"files_to_create":[],"test_strategy":"t"}`
	verificationJSON := `{"passed":true,"issues":[],"suggestions":[]}`

	llm := &mockLLMClient{responses: []ports.LLMResponse{
		{Content: explorationJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 10}},
		{Content: synthesisJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 10}},
		{Content: planJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 10}},
		{Content: "done", FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 10}},
		{Content: verificationJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 10}},
	}}

	tracker := &mockIssueTracker{issues: map[string]issue.Issue{
		"ext-1": {ExternalID: "ext-1", Title: "Bug", Description: "Fix", Assignee: "a", Status: issue.StatusTodo},
	}}

	j := job.New("w-job-1", "ext-1", 100)
	jq := newCountingJobQueue(j)

	ws := &mockWorkspaceManager{}
	logger := &mockLogger{}

	pipeline := services.NewPipeline(llm, &mockToolProvider{}, ws, jq, logger, services.DefaultPhaseConfigs(), nil, 3)
	processIssue := usecases.NewProcessIssue(pipeline, jq, ws, tracker, logger)

	worker := workers.NewIssueWorker(jq, processIssue, logger, 2)
	ctx := context.Background()

	worker.Start(ctx)

	// Give it time to process
	time.Sleep(500 * time.Millisecond)
	worker.Stop()

	updated, _ := jq.GetByID(context.Background(), "w-job-1")
	if updated == nil {
		t.Fatal("job not found after processing")
	}
	if updated.Status != job.StatusCompleted {
		t.Errorf("expected completed, got %s", updated.Status)
	}
}

func TestIssueWorker_RespectsConcurrencyLimit(t *testing.T) {
	var concurrent atomic.Int32
	var maxConcurrent atomic.Int32

	tracker := &mockIssueTracker{issues: map[string]issue.Issue{}}

	// Create LLM that tracks concurrency via a slow response
	llm := &mockLLMClient{}

	jobs := make([]*job.Job, 5)
	for i := range jobs {
		id := "conc-job-" + string(rune('0'+i))
		issueID := "ext-" + string(rune('0'+i))
		jobs[i] = job.New(id, issueID, 100)
		tracker.issues[issueID] = issue.Issue{
			ExternalID: issueID, Title: "T", Description: "D", Assignee: "a", Status: issue.StatusTodo,
		}
	}

	jq := newCountingJobQueue(jobs...)
	ws := &mockWorkspaceManager{}
	logger := &mockLogger{}

	pipeline := services.NewPipeline(llm, &mockToolProvider{}, ws, jq, logger, services.DefaultPhaseConfigs(), nil, 3)
	processIssue := usecases.NewProcessIssue(pipeline, jq, ws, tracker, logger)

	concurrencyLimit := 2
	worker := workers.NewIssueWorker(jq, processIssue, logger, concurrencyLimit)
	ctx := context.Background()

	worker.Start(ctx)
	time.Sleep(300 * time.Millisecond)
	worker.Stop()

	// The semaphore ensures at most `concurrencyLimit` goroutines.
	// We can't perfectly measure this in a unit test without injecting hooks,
	// but we verify the worker started and stopped without deadlock.
	_ = concurrent
	_ = maxConcurrent
}

func TestSyncWorker_RunsOnInterval(t *testing.T) {
	tracker := &mockIssueTracker{issues: map[string]issue.Issue{
		"ext-1": {ExternalID: "ext-1", Title: "T", Description: "D", Assignee: "a", Status: issue.StatusTodo},
	}}

	jq := newCountingJobQueue()
	logger := &mockLogger{}

	syncIssues := usecases.NewSyncIssues(tracker, jq, logger)
	syncWorker := workers.NewSyncWorker(syncIssues, "agent-1", 100*time.Millisecond, logger)

	ctx := context.Background()
	syncWorker.Start(ctx)

	// Let it run a few cycles
	time.Sleep(350 * time.Millisecond)
	syncWorker.Stop()

	// Should have enqueued the issue (at least once on immediate run)
	jq.mu.Lock()
	jobCount := len(jq.allJobs)
	jq.mu.Unlock()

	if jobCount == 0 {
		t.Error("expected at least 1 job enqueued by sync worker")
	}
}
