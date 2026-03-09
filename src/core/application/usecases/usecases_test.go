package usecases

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
)

// --- Mock implementations ---

type mockJobQueue struct {
	jobs    map[string]*job.Job
	byIssue map[string]*job.Job
	updates []*job.Job
}

func newMockJobQueue() *mockJobQueue {
	return &mockJobQueue{
		jobs:    make(map[string]*job.Job),
		byIssue: make(map[string]*job.Job),
	}
}

func (m *mockJobQueue) Enqueue(_ context.Context, j *job.Job) error {
	m.jobs[j.ID] = j
	m.byIssue[j.IssueID] = j
	return nil
}

func (m *mockJobQueue) Dequeue(_ context.Context) (*job.Job, error) {
	for _, j := range m.jobs {
		if j.Status == job.StatusPending {
			return j, nil
		}
	}
	return nil, nil
}

func (m *mockJobQueue) Update(_ context.Context, j *job.Job) error {
	m.updates = append(m.updates, j)
	m.jobs[j.ID] = j
	m.byIssue[j.IssueID] = j
	return nil
}

func (m *mockJobQueue) GetByID(_ context.Context, id string) (*job.Job, error) {
	return m.jobs[id], nil
}

func (m *mockJobQueue) GetByIssueID(_ context.Context, issueID string) (*job.Job, error) {
	return m.byIssue[issueID], nil
}

func (m *mockJobQueue) ListActive(_ context.Context) ([]*job.Job, error) {
	var active []*job.Job
	for _, j := range m.jobs {
		if j.Status.IsActive() {
			active = append(active, j)
		}
	}
	return active, nil
}

type mockIssueTracker struct {
	issues     []issue.Issue
	changed    map[string]bool
	comments   []string
}

func (m *mockIssueTracker) FetchAssignedIssues(_ context.Context, _ string) ([]issue.Issue, error) {
	return m.issues, nil
}

func (m *mockIssueTracker) GetIssue(_ context.Context, externalID string) (issue.Issue, error) {
	for _, iss := range m.issues {
		if iss.ExternalID == externalID {
			return iss, nil
		}
	}
	return issue.Issue{}, nil
}

func (m *mockIssueTracker) AddComment(_ context.Context, _ string, comment string) error {
	m.comments = append(m.comments, comment)
	return nil
}

func (m *mockIssueTracker) HasChanged(_ context.Context, externalID string, _ time.Time) (bool, error) {
	return m.changed[externalID], nil
}

type mockLogger struct{}

func (m *mockLogger) Debug(_ string, _ ...ports.Field) {}
func (m *mockLogger) Info(_ string, _ ...ports.Field)  {}
func (m *mockLogger) Warn(_ string, _ ...ports.Field)  {}
func (m *mockLogger) Error(_ string, _ ...ports.Field) {}
func (m *mockLogger) WithJob(_ string) ports.Logger    { return m }
func (m *mockLogger) WithPhase(_ job.Phase) ports.Logger { return m }

type mockLLMClient struct{}

func (m *mockLLMClient) SendMessage(_ context.Context, _ []ports.LLMMessage, _ []tool.Tool, _ ports.LLMOptions) (ports.LLMResponse, error) {
	return ports.LLMResponse{}, nil
}

type mockToolProvider struct{}

func (m *mockToolProvider) Execute(_ context.Context, _ string, _ json.RawMessage) (ports.ToolResult, error) {
	return ports.ToolResult{Success: true}, nil
}

func (m *mockToolProvider) ListTools() []tool.Tool { return nil }

type mockWorkspaceManager struct{}

func (m *mockWorkspaceManager) CreateWorktree(_ context.Context, _ string, _ string) (string, error) {
	return "/tmp/worktree", nil
}

func (m *mockWorkspaceManager) CleanupWorktree(_ context.Context, _ string) error { return nil }
func (m *mockWorkspaceManager) CreatePR(_ context.Context, _ string, _ string, _ string) (string, error) {
	return "https://github.com/pr/1", nil
}
func (m *mockWorkspaceManager) CommitChanges(_ context.Context, _ string, _ string) error {
	return nil
}

// --- SyncIssues Tests ---

func TestSyncIssues_NewIssueEnqueue(t *testing.T) {
	dueDate := time.Now().Add(48 * time.Hour)
	tracker := &mockIssueTracker{
		issues: []issue.Issue{
			{
				ID:          "1",
				ExternalID:  "EXT-1",
				Title:       "Fix bug",
				Description: "Bug in main.go",
				Status:      issue.StatusTodo,
				Assignee:    "agent",
				DueDate:     &dueDate,
			},
		},
	}

	queue := newMockJobQueue()
	sync := NewSyncIssues(tracker, queue, &mockLogger{})

	err := sync.Execute(context.Background(), "agent-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(queue.jobs) != 1 {
		t.Errorf("expected 1 job enqueued, got %d", len(queue.jobs))
	}
}

func TestSyncIssues_SkipExistingJob(t *testing.T) {
	dueDate := time.Now().Add(48 * time.Hour)
	tracker := &mockIssueTracker{
		issues: []issue.Issue{
			{
				ID:          "1",
				ExternalID:  "EXT-1",
				Title:       "Fix bug",
				Description: "Bug in main.go",
				Status:      issue.StatusTodo,
				Assignee:    "agent",
				DueDate:     &dueDate,
			},
		},
	}

	queue := newMockJobQueue()
	// Pre-existing job for this issue
	existingJob := job.New("existing-1", "EXT-1", 100)
	_ = queue.Enqueue(context.Background(), existingJob)

	sync := NewSyncIssues(tracker, queue, &mockLogger{})

	err := sync.Execute(context.Background(), "agent-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should still be just the one existing job
	if len(queue.jobs) != 1 {
		t.Errorf("expected 1 job (existing), got %d", len(queue.jobs))
	}
}

func TestSyncIssues_RequeueReturnedOnChange(t *testing.T) {
	dueDate := time.Now().Add(48 * time.Hour)
	tracker := &mockIssueTracker{
		issues: []issue.Issue{
			{
				ID:          "1",
				ExternalID:  "EXT-1",
				Title:       "Fix bug",
				Description: "Updated description",
				Status:      issue.StatusTodo,
				Assignee:    "agent",
				DueDate:     &dueDate,
			},
		},
		changed: map[string]bool{"EXT-1": true},
	}

	queue := newMockJobQueue()
	existingJob := job.New("job-1", "EXT-1", 100)
	_ = existingJob.Start()
	reason := "ambiguous"
	_ = existingJob.Return(reason)
	_ = queue.Enqueue(context.Background(), existingJob)

	sync := NewSyncIssues(tracker, queue, &mockLogger{})

	err := sync.Execute(context.Background(), "agent-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Job should have been requeued (status = pending)
	requeued := queue.jobs["job-1"]
	if requeued.Status != job.StatusPending {
		t.Errorf("expected pending status after requeue, got %s", requeued.Status)
	}
}

// --- RetryJob Tests ---

func TestRetryJob_Success(t *testing.T) {
	queue := newMockJobQueue()
	j := job.New("job-1", "EXT-1", 100)
	_ = j.Start()
	_ = j.Fail("some error")
	_ = queue.Enqueue(context.Background(), j)

	retry := NewRetryJob(queue, &mockLogger{}, 3)
	err := retry.Execute(context.Background(), "job-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if j.Status != job.StatusPending {
		t.Errorf("expected pending, got %s", j.Status)
	}
	if j.RetryCount != 1 {
		t.Errorf("expected retry count 1, got %d", j.RetryCount)
	}
}

// --- CancelJob Tests ---

func TestCancelJob_Success(t *testing.T) {
	queue := newMockJobQueue()
	j := job.New("job-1", "EXT-1", 100)
	_ = queue.Enqueue(context.Background(), j)

	cancel := NewCancelJob(queue, &mockLogger{})
	err := cancel.Execute(context.Background(), "job-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if j.Status != job.StatusCancelled {
		t.Errorf("expected cancelled, got %s", j.Status)
	}
}

func TestCancelJob_NotFound(t *testing.T) {
	queue := newMockJobQueue()
	cancel := NewCancelJob(queue, &mockLogger{})

	err := cancel.Execute(context.Background(), "nonexistent")
	if err == nil {
		t.Fatal("expected error for nonexistent job")
	}
}
