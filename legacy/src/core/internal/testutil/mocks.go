package testutil

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// --- Mock LLM Client ---

// MockLLMResponse pairs a response with an optional error.
type MockLLMResponse struct {
	Resp ports.LLMResponse
	Err  error
}

// MockLLMClient implements output.LLMClient for tests.
type MockLLMClient struct {
	mu        sync.Mutex
	responses []MockLLMResponse
	callIdx   int
	Calls     [][]ports.LLMMessage
}

func NewMockLLM(responses ...MockLLMResponse) *MockLLMClient {
	return &MockLLMClient{responses: responses}
}

func (m *MockLLMClient) SendMessage(_ context.Context, messages []ports.LLMMessage, _ []tool.Tool, _ ports.LLMOptions) (ports.LLMResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.Calls = append(m.Calls, messages)

	if m.callIdx >= len(m.responses) {
		return ports.LLMResponse{
			Content:      "default response",
			FinishReason: ports.FinishStop,
		}, nil
	}
	r := m.responses[m.callIdx]
	m.callIdx++
	return r.Resp, r.Err
}

func (m *MockLLMClient) CallCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.Calls)
}

func (m *MockLLMClient) ModelLimits(_ string) ports.ModelLimits {
	return ports.ModelLimits{ContextWindow: 128_000, MaxOutput: 8_192}
}

// --- Mock Tool Provider ---

// ToolExecFunc is a callback for tool execution in tests.
type ToolExecFunc func(ctx context.Context, name string, args json.RawMessage) (ports.ToolResult, error)

// MockToolProvider implements output.ToolProvider for tests.
type MockToolProvider struct {
	Tools  []tool.Tool
	ExecFn ToolExecFunc
	mu     sync.Mutex
	execs  []string
}

func NewMockToolProvider(tools []tool.Tool, fn ToolExecFunc) *MockToolProvider {
	return &MockToolProvider{Tools: tools, ExecFn: fn}
}

func (m *MockToolProvider) Execute(ctx context.Context, toolName string, args json.RawMessage) (ports.ToolResult, error) {
	m.mu.Lock()
	m.execs = append(m.execs, toolName)
	m.mu.Unlock()

	if m.ExecFn != nil {
		return m.ExecFn(ctx, toolName, args)
	}
	return ports.ToolResult{Success: true, Output: "ok"}, nil
}

func (m *MockToolProvider) ListTools() []tool.Tool {
	return m.Tools
}

func (m *MockToolProvider) ExecCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.execs)
}

// --- Mock Logger ---

// MockLogger implements output.Logger for tests.
type MockLogger struct {
	mu       sync.Mutex
	Messages []string
}

func NewMockLogger() *MockLogger { return &MockLogger{} }

func (l *MockLogger) Debug(msg string, _ ...ports.Field) {
	l.mu.Lock()
	l.Messages = append(l.Messages, msg)
	l.mu.Unlock()
}

func (l *MockLogger) Info(msg string, _ ...ports.Field) {
	l.mu.Lock()
	l.Messages = append(l.Messages, msg)
	l.mu.Unlock()
}

func (l *MockLogger) Warn(msg string, _ ...ports.Field) {
	l.mu.Lock()
	l.Messages = append(l.Messages, msg)
	l.mu.Unlock()
}

func (l *MockLogger) Error(msg string, _ ...ports.Field) {
	l.mu.Lock()
	l.Messages = append(l.Messages, msg)
	l.mu.Unlock()
}

func (l *MockLogger) WithJob(_ string) output.Logger      { return l }
func (l *MockLogger) WithPhase(_ job.Phase) output.Logger { return l }

// --- Mock Job Queue ---

// MockJobQueue implements output.JobQueue for tests.
type MockJobQueue struct {
	mu    sync.Mutex
	Jobs  map[string]*job.Job
	Queue []*job.Job
}

func NewMockJobQueue() *MockJobQueue {
	return &MockJobQueue{Jobs: make(map[string]*job.Job)}
}

func (q *MockJobQueue) Enqueue(_ context.Context, j *job.Job) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.Jobs[j.ID] = j
	q.Queue = append(q.Queue, j)
	return nil
}

func (q *MockJobQueue) Dequeue(_ context.Context) (*job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.Queue) == 0 {
		return nil, nil
	}
	j := q.Queue[0]
	q.Queue = q.Queue[1:]
	return j, nil
}

func (q *MockJobQueue) Update(_ context.Context, j *job.Job) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.Jobs[j.ID] = j
	return nil
}

func (q *MockJobQueue) GetByID(_ context.Context, id string) (*job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.Jobs[id], nil
}

func (q *MockJobQueue) GetByIssueID(_ context.Context, issueID string) (*job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.Jobs {
		if j.IssueID == issueID {
			return j, nil
		}
	}
	return nil, nil
}

func (q *MockJobQueue) GetByIssueIDAndProject(_ context.Context, issueID, projectID string) (*job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.Jobs {
		if j.IssueID == issueID && j.ProjectID == projectID {
			return j, nil
		}
	}
	return nil, nil
}

func (q *MockJobQueue) ListActive(_ context.Context) ([]*job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	var active []*job.Job
	for _, j := range q.Jobs {
		if j.Status.IsActive() {
			active = append(active, j)
		}
	}
	return active, nil
}

func (q *MockJobQueue) ListByIssueID(_ context.Context, issueID string) ([]*job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	var jobs []*job.Job
	for _, j := range q.Jobs {
		if j.IssueID == issueID {
			jobs = append(jobs, j)
		}
	}
	return jobs, nil
}

func (q *MockJobQueue) ListSubJobs(_ context.Context, _ string) ([]*job.Job, error) {
	return nil, nil
}

func (q *MockJobQueue) ReclaimStale(_ context.Context, _ time.Duration) ([]string, error) {
	return nil, nil
}

func (q *MockJobQueue) Heartbeat(_ context.Context, _ string) error { return nil }

// --- Mock Issue Tracker ---

// MockIssueTracker implements output.IssueTracker for tests.
type MockIssueTracker struct {
	mu                  sync.Mutex
	Issues              map[string]issue.Issue
	Comments            map[string][]string
	Changed             map[string]bool
	Statuses            map[string]issue.Status
	Labels              map[string][]string
	ClarificationStates map[string]issue.ClarificationState
}

func NewMockIssueTracker() *MockIssueTracker {
	return &MockIssueTracker{
		Issues:              make(map[string]issue.Issue),
		Comments:            make(map[string][]string),
		Changed:             make(map[string]bool),
		Statuses:            make(map[string]issue.Status),
		Labels:              make(map[string][]string),
		ClarificationStates: make(map[string]issue.ClarificationState),
	}
}

func (t *MockIssueTracker) GetSchema(_ context.Context, _ string) (json.RawMessage, error) {
	return nil, nil
}

func (t *MockIssueTracker) FetchAssignedIssues(_ context.Context, _ string) ([]issue.Issue, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var all []issue.Issue
	for _, iss := range t.Issues {
		all = append(all, iss)
	}
	return all, nil
}

func (t *MockIssueTracker) GetIssue(_ context.Context, externalID string) (issue.Issue, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	iss, ok := t.Issues[externalID]
	if !ok {
		return issue.Issue{}, nil
	}
	return iss, nil
}

func (t *MockIssueTracker) UpdateStatus(_ context.Context, externalID string, status issue.Status) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Statuses[externalID] = status
	return nil
}

func (t *MockIssueTracker) AddComment(_ context.Context, externalID string, comment string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Comments[externalID] = append(t.Comments[externalID], comment)
	return nil
}

func (t *MockIssueTracker) HasChanged(_ context.Context, externalID string, _ time.Time) (bool, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.Changed[externalID], nil
}

func (t *MockIssueTracker) GetLabels(_ context.Context, externalID string) ([]string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.Labels[externalID], nil
}

func (t *MockIssueTracker) SetLabels(_ context.Context, externalID string, labels []string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Labels[externalID] = labels
	return nil
}

func (t *MockIssueTracker) AddLabel(_ context.Context, externalID string, label string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.Labels[externalID] = append(t.Labels[externalID], label)
	return nil
}

func (t *MockIssueTracker) RemoveLabel(_ context.Context, externalID string, label string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	var filtered []string
	for _, l := range t.Labels[externalID] {
		if l != label {
			filtered = append(filtered, l)
		}
	}
	t.Labels[externalID] = filtered
	return nil
}

func (t *MockIssueTracker) CheckRelevance(_ context.Context, externalID string, _ time.Time) (issue.ChangeRelevance, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.Changed[externalID] {
		return issue.RelevanceSubstance, nil
	}
	return issue.RelevanceNone, nil
}

func (t *MockIssueTracker) GetClarificationState(_ context.Context, externalID string) (issue.ClarificationState, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	state, ok := t.ClarificationStates[externalID]
	if !ok {
		return issue.ClarificationNone, nil
	}
	return state, nil
}

func (t *MockIssueTracker) RequestClarification(_ context.Context, externalID string, questions []string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.ClarificationStates[externalID] = issue.ClarificationPending
	return nil
}

// --- Mock Workspace Manager ---

// MockWorkspaceManager implements output.WorkspaceManager for tests.
type MockWorkspaceManager struct {
	mu          sync.Mutex
	Worktrees   map[string]string
	Commits     []string
	PRs         []string
	CreatePRURL string
}

func NewMockWorkspaceManager() *MockWorkspaceManager {
	return &MockWorkspaceManager{
		Worktrees:   make(map[string]string),
		CreatePRURL: "https://github.com/test/repo/pull/1",
	}
}

func (w *MockWorkspaceManager) CreateWorktree(_ context.Context, issueID string, _, _ string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	path := "/tmp/worktrees/" + issueID
	w.Worktrees[issueID] = path
	return path, nil
}

func (w *MockWorkspaceManager) CleanupWorktree(_ context.Context, issueID string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.Worktrees, issueID)
	return nil
}

func (w *MockWorkspaceManager) CreatePR(_ context.Context, _, _, _, _ string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.PRs = append(w.PRs, "pr")
	return w.CreatePRURL, nil
}

func (w *MockWorkspaceManager) CommitChanges(_ context.Context, _ string, msg string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.Commits = append(w.Commits, msg)
	return nil
}
