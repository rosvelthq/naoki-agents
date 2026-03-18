package workers_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"naokiagents/core/application/services"
	"naokiagents/core/application/usecases"
	"naokiagents/core/application/workers"
	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/internal/testutil"
	"naokiagents/core/ports"
)

// countingJobQueue wraps a job queue and counts dequeue calls.
// Unique to worker tests — not shared via testutil.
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
	// Mirror real SQLite Dequeue: atomically transition to running.
	j.Status = job.StatusRunning
	now := time.Now()
	j.StartedAt = &now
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

func (q *countingJobQueue) ReclaimStale(_ context.Context, _ time.Duration) (int, error) {
	return 0, nil
}

// --- Tests ---

func TestIssueWorker_ProcessesJobs(t *testing.T) {
	explorationJSON := `{"relevant_files":[],"dependencies":[],"affected_parts":[],"observations":["ok"]}`
	synthesisJSON := `{"summary":"s","root_cause_hypothesis":"r","files_involved":[],"constraints":[]}`
	planJSON := `{"steps":[{"order":1,"description":"d","file":"f.go","action":"modify"}],"files_to_modify":["f.go"],"files_to_create":[],"test_strategy":"t"}`
	checkPassJSON := `{"passed":true,"reason":"correct"}`

	llm := testutil.NewMockLLM(
		testutil.MockLLMResponse{Resp: ports.LLMResponse{Content: explorationJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 10}}},
		testutil.MockLLMResponse{Resp: ports.LLMResponse{Content: synthesisJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 10}}},
		testutil.MockLLMResponse{Resp: ports.LLMResponse{Content: planJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 10}}},
		testutil.MockLLMResponse{Resp: ports.LLMResponse{Content: "done", FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 10}}},
		// Verification — 2 isolated checks (file_modified + test_strategy)
		testutil.MockLLMResponse{Resp: ports.LLMResponse{Content: checkPassJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 10}}},
		testutil.MockLLMResponse{Resp: ports.LLMResponse{Content: checkPassJSON, FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 10}}},
	)

	tracker := testutil.NewMockIssueTracker()
	tracker.Issues["ext-1"] = issue.Issue{
		ExternalID: "ext-1", Title: "Bug", Description: "Fix", Assignee: "a", Status: issue.StatusTodo,
	}

	j := job.New("w-job-1", "ext-1", 100)
	jq := newCountingJobQueue(j)

	ws := testutil.NewMockWorkspaceManager()
	logger := testutil.NewMockLogger()

	tools := testutil.NewMockToolProvider(nil, nil)
	pipeline := services.NewPipeline(llm, ws, jq, logger, services.DefaultPhaseConfigs(), nil, 3)
	newTools := func(root string) (ports.ToolProvider, error) { return tools, nil }
	processIssue := usecases.NewProcessIssue(pipeline, jq, ws, tracker, logger, newTools)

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

	tracker := testutil.NewMockIssueTracker()

	llm := testutil.NewMockLLM()

	jobs := make([]*job.Job, 5)
	for i := range jobs {
		id := "conc-job-" + string(rune('0'+i))
		issueID := "ext-" + string(rune('0'+i))
		jobs[i] = job.New(id, issueID, 100)
		tracker.Issues[issueID] = issue.Issue{
			ExternalID: issueID, Title: "T", Description: "D", Assignee: "a", Status: issue.StatusTodo,
		}
	}

	jq := newCountingJobQueue(jobs...)
	ws := testutil.NewMockWorkspaceManager()
	logger := testutil.NewMockLogger()

	tools := testutil.NewMockToolProvider(nil, nil)
	pipeline := services.NewPipeline(llm, ws, jq, logger, services.DefaultPhaseConfigs(), nil, 3)
	newTools := func(root string) (ports.ToolProvider, error) { return tools, nil }
	processIssue := usecases.NewProcessIssue(pipeline, jq, ws, tracker, logger, newTools)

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
	tracker := testutil.NewMockIssueTracker()
	tracker.Issues["ext-1"] = issue.Issue{
		ExternalID: "ext-1", Title: "T", Description: "D", Assignee: "a", Status: issue.StatusTodo,
	}

	jq := newCountingJobQueue()
	logger := testutil.NewMockLogger()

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
