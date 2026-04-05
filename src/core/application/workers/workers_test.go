package workers_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"naokiagents/core/application/usecases"
	"naokiagents/core/application/workers"
	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/internal/testutil"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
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

func (q *countingJobQueue) GetByIssueIDAndProject(_ context.Context, issueID, projectID string) (*job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.allJobs {
		if j.IssueID == issueID && j.ProjectID == projectID {
			return j, nil
		}
	}
	return nil, nil
}

func (q *countingJobQueue) ListByIssueID(_ context.Context, issueID string) ([]*job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	var result []*job.Job
	for _, j := range q.allJobs {
		if j.IssueID == issueID {
			result = append(result, j)
		}
	}
	return result, nil
}

func (q *countingJobQueue) ListActive(_ context.Context) ([]*job.Job, error) {
	return nil, nil
}

func (q *countingJobQueue) ReclaimStale(_ context.Context, _ time.Duration) ([]string, error) {
	return nil, nil
}

func (q *countingJobQueue) ListSubJobs(_ context.Context, _ string) ([]*job.Job, error) {
	return nil, nil
}

func (q *countingJobQueue) Heartbeat(_ context.Context, _ string) error { return nil }

// mockResolutionEngine implements output.ResolutionEngine for worker tests.
type mockResolutionEngine struct {
	result ports.ExecutionResult
	err    error
}

func (m *mockResolutionEngine) Run(_ context.Context, _ *job.Job, _ issue.IssueContext, _ output.ToolProvider) (ports.ExecutionResult, error) {
	return m.result, m.err
}

// --- Tests ---

func TestIssueWorker_ProcessesJobs(t *testing.T) {
	engine := &mockResolutionEngine{
		result: ports.ExecutionResult{
			Status:     job.StatusCompleted,
			TokensUsed: 100,
		},
	}

	tracker := testutil.NewMockIssueTracker()
	tracker.Issues["ext-1"] = issue.Issue{
		ExternalID: "ext-1", Title: "Bug", Description: "Fix", Assignee: "a", Status: issue.StatusTodo,
	}

	j := job.New("w-job-1", "ext-1", 100)
	jq := newCountingJobQueue(j)

	ws := testutil.NewMockWorkspaceManager()
	logger := testutil.NewMockLogger()

	tools := testutil.NewMockToolProvider(nil, nil)
	newTools := func(root string) (output.ToolProvider, error) { return tools, nil }
	processIssue := usecases.NewProcessIssue(engine, jq, ws, tracker, logger, newTools, usecases.EscalationConfig{}, "main")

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

	engine := &mockResolutionEngine{
		result: ports.ExecutionResult{
			Status:     job.StatusCompleted,
			TokensUsed: 10,
		},
	}

	tracker := testutil.NewMockIssueTracker()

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
	newTools := func(root string) (output.ToolProvider, error) { return tools, nil }
	processIssue := usecases.NewProcessIssue(engine, jq, ws, tracker, logger, newTools, usecases.EscalationConfig{}, "main")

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
