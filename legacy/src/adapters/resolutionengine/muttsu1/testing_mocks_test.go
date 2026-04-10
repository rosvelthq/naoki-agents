package muttsu1_test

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

type mockLLMResponse struct {
	Resp ports.LLMResponse
	Err  error
}

type mockLLMClient struct {
	mu        sync.Mutex
	responses []mockLLMResponse
	callIdx   int
	calls     [][]ports.LLMMessage
}

func newMockLLM(responses ...mockLLMResponse) *mockLLMClient {
	return &mockLLMClient{responses: responses}
}

func (m *mockLLMClient) SendMessage(_ context.Context, messages []ports.LLMMessage, _ []tool.Tool, _ ports.LLMOptions) (ports.LLMResponse, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.calls = append(m.calls, messages)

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

func (m *mockLLMClient) CallCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.calls)
}

func (m *mockLLMClient) ModelLimits(_ string) ports.ModelLimits {
	return ports.ModelLimits{ContextWindow: 128_000, MaxOutput: 8_192}
}

// --- Mock Tool Provider ---

type mockToolProvider struct {
	tools  []tool.Tool
	execFn func(ctx context.Context, name string, args json.RawMessage) (ports.ToolResult, error)
	mu     sync.Mutex
	execs  []string
}

func newMockToolProvider(tools []tool.Tool, fn func(ctx context.Context, name string, args json.RawMessage) (ports.ToolResult, error)) *mockToolProvider {
	return &mockToolProvider{tools: tools, execFn: fn}
}

func (m *mockToolProvider) Execute(ctx context.Context, toolName string, args json.RawMessage) (ports.ToolResult, error) {
	m.mu.Lock()
	m.execs = append(m.execs, toolName)
	m.mu.Unlock()

	if m.execFn != nil {
		return m.execFn(ctx, toolName, args)
	}
	return ports.ToolResult{Success: true, Output: "ok"}, nil
}

func (m *mockToolProvider) ListTools() []tool.Tool {
	return m.tools
}

func (m *mockToolProvider) ExecCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.execs)
}

// sequencingToolProvider returns different results for shell_exec based on call count.
// Used to simulate failing tests on first verification, passing on retry.
type sequencingToolProvider struct {
	mu               sync.Mutex
	shellExecCount   int
	shellExecResults []ports.ToolResult
	defaultResult    ports.ToolResult
}

func newSequencingToolProvider(shellResults []ports.ToolResult) *sequencingToolProvider {
	return &sequencingToolProvider{
		shellExecResults: shellResults,
		defaultResult:    ports.ToolResult{Success: true, Output: "ok"},
	}
}

func (p *sequencingToolProvider) Execute(_ context.Context, toolName string, _ json.RawMessage) (ports.ToolResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if toolName == "shell_exec" {
		idx := p.shellExecCount
		p.shellExecCount++
		if idx < len(p.shellExecResults) {
			return p.shellExecResults[idx], nil
		}
		// Default to passing tests if we run out of results.
		return ports.ToolResult{Success: true, Output: "ok\n--- PASS: Test (0.00s)\nPASS"}, nil
	}
	return p.defaultResult, nil
}

func (p *sequencingToolProvider) ListTools() []tool.Tool {
	return nil
}

// --- Mock Logger ---

type mockLogger struct {
	mu       sync.Mutex
	messages []string
}

func newMockLogger() *mockLogger { return &mockLogger{} }

func (l *mockLogger) Debug(msg string, _ ...ports.Field) {
	l.mu.Lock()
	l.messages = append(l.messages, msg)
	l.mu.Unlock()
}

func (l *mockLogger) Info(msg string, _ ...ports.Field) {
	l.mu.Lock()
	l.messages = append(l.messages, msg)
	l.mu.Unlock()
}

func (l *mockLogger) Warn(msg string, _ ...ports.Field) {
	l.mu.Lock()
	l.messages = append(l.messages, msg)
	l.mu.Unlock()
}

func (l *mockLogger) Error(msg string, _ ...ports.Field) {
	l.mu.Lock()
	l.messages = append(l.messages, msg)
	l.mu.Unlock()
}

func (l *mockLogger) WithJob(_ string) output.Logger      { return l }
func (l *mockLogger) WithPhase(_ job.Phase) output.Logger { return l }

// --- Mock Job Queue ---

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

func (q *mockJobQueue) GetByIssueIDAndProject(_ context.Context, issueID, projectID string) (*job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, j := range q.jobs {
		if j.IssueID == issueID && j.ProjectID == projectID {
			return j, nil
		}
	}
	return nil, nil
}

func (q *mockJobQueue) ListByIssueID(_ context.Context, issueID string) ([]*job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	var result []*job.Job
	for _, j := range q.jobs {
		if j.IssueID == issueID {
			result = append(result, j)
		}
	}
	return result, nil
}

func (q *mockJobQueue) ListActive(_ context.Context) ([]*job.Job, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	var active []*job.Job
	for _, j := range q.jobs {
		if j.Status.IsActive() {
			active = append(active, j)
		}
	}
	return active, nil
}

func (q *mockJobQueue) ListSubJobs(_ context.Context, _ string) ([]*job.Job, error) {
	return nil, nil
}

func (q *mockJobQueue) ReclaimStale(_ context.Context, _ time.Duration) ([]string, error) {
	return nil, nil
}

func (q *mockJobQueue) Heartbeat(_ context.Context, _ string) error { return nil }

// --- Mock Workspace Manager ---

type mockWorkspaceManager struct {
	mu          sync.Mutex
	worktrees   map[string]string
	commits     []string
	prs         []string
	createPRURL string
}

func newMockWorkspaceManager() *mockWorkspaceManager {
	return &mockWorkspaceManager{
		worktrees:   make(map[string]string),
		createPRURL: "https://github.com/test/repo/pull/1",
	}
}

func (w *mockWorkspaceManager) CreateWorktree(_ context.Context, issueID string, _ string, _ string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	path := "/tmp/worktrees/" + issueID
	w.worktrees[issueID] = path
	return path, nil
}

func (w *mockWorkspaceManager) CleanupWorktree(_ context.Context, issueID string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.worktrees, issueID)
	return nil
}

func (w *mockWorkspaceManager) CreatePR(_ context.Context, _ string, _ string, _ string, _ string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.prs = append(w.prs, "pr")
	return w.createPRURL, nil
}

func (w *mockWorkspaceManager) CommitChanges(_ context.Context, _ string, msg string) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.commits = append(w.commits, msg)
	return nil
}

// --- Mock Issue Tracker ---

type mockIssueTracker struct {
	issues   map[string]issue.Issue
	comments map[string][]string
	changed  map[string]bool
}

func newMockIssueTracker() *mockIssueTracker {
	return &mockIssueTracker{
		issues:   make(map[string]issue.Issue),
		comments: make(map[string][]string),
		changed:  make(map[string]bool),
	}
}

func (t *mockIssueTracker) FetchAssignedIssues(_ context.Context, _ string) ([]issue.Issue, error) {
	var all []issue.Issue
	for _, iss := range t.issues {
		all = append(all, iss)
	}
	return all, nil
}

func (t *mockIssueTracker) GetIssue(_ context.Context, externalID string) (issue.Issue, error) {
	iss, ok := t.issues[externalID]
	if !ok {
		return issue.Issue{}, nil
	}
	return iss, nil
}

func (t *mockIssueTracker) UpdateStatus(_ context.Context, _ string, _ issue.Status) error {
	return nil
}

func (t *mockIssueTracker) AddComment(_ context.Context, externalID string, comment string) error {
	t.comments[externalID] = append(t.comments[externalID], comment)
	return nil
}

func (t *mockIssueTracker) HasChanged(_ context.Context, externalID string, _ time.Time) (bool, error) {
	return t.changed[externalID], nil
}
