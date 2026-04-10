package hatsu1

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// --- Mock Logger ---

type mockLogger struct{}

func (m *mockLogger) Debug(msg string, fields ...ports.Field) {}
func (m *mockLogger) Info(msg string, fields ...ports.Field)  {}
func (m *mockLogger) Warn(msg string, fields ...ports.Field)  {}
func (m *mockLogger) Error(msg string, fields ...ports.Field) {}
func (m *mockLogger) WithJob(jobID string) output.Logger       { return m }
func (m *mockLogger) WithPhase(phase job.Phase) output.Logger  { return m }

// --- Mock LLM Client ---

type llmCall struct {
	messages []ports.LLMMessage
	tools    []tool.Tool
}

type mockLLM struct {
	responses []ports.LLMResponse
	calls     []llmCall
	callIdx   int
}

func (m *mockLLM) SendMessage(_ context.Context, messages []ports.LLMMessage, tools []tool.Tool, _ ports.LLMOptions) (ports.LLMResponse, error) {
	m.calls = append(m.calls, llmCall{messages: messages, tools: tools})
	if m.callIdx >= len(m.responses) {
		return ports.LLMResponse{}, fmt.Errorf("no more mock responses (call %d)", m.callIdx)
	}
	resp := m.responses[m.callIdx]
	m.callIdx++
	return resp, nil
}

func (m *mockLLM) ModelLimits(_ string) ports.ModelLimits {
	return ports.ModelLimits{ContextWindow: 128_000, MaxOutput: 8_192}
}

// --- Mock Tool Provider ---

type mockToolProvider struct {
	tools   []tool.Tool
	results map[string]ports.ToolResult
	errors  map[string]error
}

func (m *mockToolProvider) ListTools() []tool.Tool { return m.tools }

func (m *mockToolProvider) Execute(_ context.Context, name string, _ json.RawMessage) (ports.ToolResult, error) {
	if err, ok := m.errors[name]; ok {
		return ports.ToolResult{}, err
	}
	if result, ok := m.results[name]; ok {
		return result, nil
	}
	return ports.ToolResult{Success: true, Output: "ok"}, nil
}

// --- Mock Workspace / JobQueue (not used by hatsu1 loop, but required for constructor) ---

type mockWorkspace struct{}

func (m *mockWorkspace) CreateWorktree(_ context.Context, _, _, _ string) (string, error) {
	return "/tmp/worktree", nil
}
func (m *mockWorkspace) CleanupWorktree(_ context.Context, _ string) error { return nil }
func (m *mockWorkspace) CreatePR(_ context.Context, _, _, _, _ string) (string, error) {
	return "", nil
}
func (m *mockWorkspace) CommitChanges(_ context.Context, _, _ string) error { return nil }

type mockJobQueue struct{}

func (m *mockJobQueue) Enqueue(_ context.Context, _ *job.Job) error                { return nil }
func (m *mockJobQueue) Dequeue(_ context.Context) (*job.Job, error)                { return nil, nil }
func (m *mockJobQueue) Update(_ context.Context, _ *job.Job) error                 { return nil }
func (m *mockJobQueue) GetByID(_ context.Context, _ string) (*job.Job, error)      { return nil, nil }
func (m *mockJobQueue) GetByIssueID(_ context.Context, _ string) (*job.Job, error) { return nil, nil }
func (m *mockJobQueue) GetByIssueIDAndProject(_ context.Context, _, _ string) (*job.Job, error) {
	return nil, nil
}
func (m *mockJobQueue) ListByIssueID(_ context.Context, _ string) ([]*job.Job, error) {
	return nil, nil
}
func (m *mockJobQueue) ListActive(_ context.Context) ([]*job.Job, error)            { return nil, nil }
func (m *mockJobQueue) ListSubJobs(_ context.Context, _ string) ([]*job.Job, error) { return nil, nil }
func (m *mockJobQueue) ReclaimStale(_ context.Context, _ time.Duration) ([]string, error) {
	return nil, nil
}
func (m *mockJobQueue) Heartbeat(_ context.Context, _ string) error { return nil }

// --- Helpers ---

func newTestEngine(llm output.LLMClient) *Engine {
	return New(llm, &mockWorkspace{}, &mockJobQueue{}, &mockLogger{}, DefaultConfig())
}

func newRunningJob() *job.Job {
	j := job.New("job-1", "issue-1", 1)
	_ = j.Start()
	return j
}

func testIssueContext() issue.IssueContext {
	return issue.IssueContext{
		Objective:     "Fix the bug in auth module",
		Context:       "Users are getting 401 errors after token refresh",
		RelevantFiles: []string{"auth/token.go", "auth/middleware.go"},
		Constraints:   []string{"Do not change the public API"},
	}
}

func doneToolCall(summary string) ports.LLMToolCall {
	args, _ := json.Marshal(map[string]string{"summary": summary})
	return ports.LLMToolCall{ID: "call-done", Name: "done", Arguments: args}
}

func returnToolCall(reason string) ports.LLMToolCall {
	args, _ := json.Marshal(map[string]string{"reason": reason})
	return ports.LLMToolCall{ID: "call-return", Name: "return_to_author", Arguments: args}
}

func regularToolCall(name string) ports.LLMToolCall {
	args, _ := json.Marshal(map[string]string{"path": "foo.go"})
	return ports.LLMToolCall{ID: "call-" + name, Name: name, Arguments: args}
}

// --- Tests ---

func TestEngine_DoneTool(t *testing.T) {
	llm := &mockLLM{
		responses: []ports.LLMResponse{
			{
				FinishReason: ports.FinishToolCalls,
				ToolCalls:    []ports.LLMToolCall{doneToolCall("Fixed the auth bug")},
				Usage:        ports.TokenUsage{TotalTokens: 100},
			},
		},
	}

	engine := newTestEngine(llm)
	result, err := engine.Run(context.Background(), newRunningJob(), testIssueContext(), &mockToolProvider{})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Status != job.StatusCompleted {
		t.Errorf("expected StatusCompleted, got %v", result.Status)
	}
	if result.TokensUsed != 100 {
		t.Errorf("expected 100 tokens, got %d", result.TokensUsed)
	}
}

func TestEngine_ReturnToAuthor(t *testing.T) {
	llm := &mockLLM{
		responses: []ports.LLMResponse{
			{
				FinishReason: ports.FinishToolCalls,
				ToolCalls:    []ports.LLMToolCall{returnToolCall("Need more details about the token format")},
				Usage:        ports.TokenUsage{TotalTokens: 50},
			},
		},
	}

	engine := newTestEngine(llm)
	result, err := engine.Run(context.Background(), newRunningJob(), testIssueContext(), &mockToolProvider{})

	if err != ports.ErrIssueReturned {
		t.Fatalf("expected ErrIssueReturned, got %v", err)
	}
	if result.Status != job.StatusReturned {
		t.Errorf("expected StatusReturned, got %v", result.Status)
	}
}

func TestEngine_ImplicitDone(t *testing.T) {
	llm := &mockLLM{
		responses: []ports.LLMResponse{
			{
				FinishReason: ports.FinishStop,
				Content:      "All done, the fix is applied.",
				Usage:        ports.TokenUsage{TotalTokens: 80},
			},
		},
	}

	engine := newTestEngine(llm)
	result, err := engine.Run(context.Background(), newRunningJob(), testIssueContext(), &mockToolProvider{})

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Status != job.StatusCompleted {
		t.Errorf("expected StatusCompleted, got %v", result.Status)
	}
}

func TestEngine_ToolExecution(t *testing.T) {
	llm := &mockLLM{
		responses: []ports.LLMResponse{
			{
				FinishReason: ports.FinishToolCalls,
				ToolCalls:    []ports.LLMToolCall{regularToolCall("read_file")},
				Usage:        ports.TokenUsage{TotalTokens: 60},
			},
			{
				FinishReason: ports.FinishToolCalls,
				ToolCalls:    []ports.LLMToolCall{doneToolCall("Read the file and fixed it")},
				Usage:        ports.TokenUsage{TotalTokens: 40},
			},
		},
	}

	tp := &mockToolProvider{
		tools: []tool.Tool{{Name: "read_file", Description: "Read a file"}},
		results: map[string]ports.ToolResult{
			"read_file": {Success: true, Output: "file contents here"},
		},
	}

	engine := newTestEngine(llm)
	result, err := engine.Run(context.Background(), newRunningJob(), testIssueContext(), tp)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Status != job.StatusCompleted {
		t.Errorf("expected StatusCompleted, got %v", result.Status)
	}
	if result.TokensUsed != 100 {
		t.Errorf("expected 100 tokens, got %d", result.TokensUsed)
	}
}

func TestEngine_ConsecutiveToolFailures(t *testing.T) {
	failCall := regularToolCall("write_file")

	llm := &mockLLM{
		responses: []ports.LLMResponse{
			{FinishReason: ports.FinishToolCalls, ToolCalls: []ports.LLMToolCall{failCall}, Usage: ports.TokenUsage{TotalTokens: 30}},
			{FinishReason: ports.FinishToolCalls, ToolCalls: []ports.LLMToolCall{failCall}, Usage: ports.TokenUsage{TotalTokens: 30}},
			{FinishReason: ports.FinishToolCalls, ToolCalls: []ports.LLMToolCall{failCall}, Usage: ports.TokenUsage{TotalTokens: 30}},
		},
	}

	tp := &mockToolProvider{
		errors: map[string]error{
			"write_file": fmt.Errorf("permission denied"),
		},
	}

	engine := newTestEngine(llm)
	result, err := engine.Run(context.Background(), newRunningJob(), testIssueContext(), tp)

	if err == nil {
		t.Fatal("expected error for consecutive failures")
	}
	if result.Status != job.StatusFailed {
		t.Errorf("expected StatusFailed, got %v", result.Status)
	}
}

func TestEngine_MaxIterations(t *testing.T) {
	// Create an engine with max 3 iterations that never calls done.
	cfg := DefaultConfig()
	cfg.MaxIterations = 3

	// Each response has a tool call that succeeds, but never calls done.
	llm := &mockLLM{
		responses: []ports.LLMResponse{
			{FinishReason: ports.FinishToolCalls, ToolCalls: []ports.LLMToolCall{regularToolCall("read_file")}, Usage: ports.TokenUsage{TotalTokens: 30}},
			{FinishReason: ports.FinishToolCalls, ToolCalls: []ports.LLMToolCall{regularToolCall("read_file")}, Usage: ports.TokenUsage{TotalTokens: 30}},
			{FinishReason: ports.FinishToolCalls, ToolCalls: []ports.LLMToolCall{regularToolCall("read_file")}, Usage: ports.TokenUsage{TotalTokens: 30}},
		},
	}

	tp := &mockToolProvider{
		results: map[string]ports.ToolResult{
			"read_file": {Success: true, Output: "contents"},
		},
	}

	engine := New(llm, &mockWorkspace{}, &mockJobQueue{}, &mockLogger{}, cfg)
	result, err := engine.Run(context.Background(), newRunningJob(), testIssueContext(), tp)

	if err == nil {
		t.Fatal("expected error for max iterations")
	}
	if result.Status != job.StatusFailed {
		t.Errorf("expected StatusFailed, got %v", result.Status)
	}
}

func TestEngine_ContextCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // cancel immediately

	llm := &mockLLM{
		responses: []ports.LLMResponse{
			{FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 10}},
		},
	}

	engine := newTestEngine(llm)
	result, err := engine.Run(ctx, newRunningJob(), testIssueContext(), &mockToolProvider{})

	if err == nil {
		t.Fatal("expected error for cancelled context")
	}
	if result.Status != job.StatusFailed {
		t.Errorf("expected StatusFailed, got %v", result.Status)
	}
}

func TestEngine_VirtualToolsInjected(t *testing.T) {
	llm := &mockLLM{
		responses: []ports.LLMResponse{
			{FinishReason: ports.FinishToolCalls, ToolCalls: []ports.LLMToolCall{doneToolCall("done")}, Usage: ports.TokenUsage{TotalTokens: 10}},
		},
	}

	platformTools := []tool.Tool{
		{Name: "read_file", Description: "Read a file"},
		{Name: "write_file", Description: "Write a file"},
	}
	tp := &mockToolProvider{tools: platformTools}

	engine := newTestEngine(llm)
	_, _ = engine.Run(context.Background(), newRunningJob(), testIssueContext(), tp)

	if len(llm.calls) != 1 {
		t.Fatalf("expected 1 LLM call, got %d", len(llm.calls))
	}

	toolsSent := llm.calls[0].tools
	// Should have platform tools + 2 virtual tools (done, return_to_author).
	expectedCount := len(platformTools) + 2
	if len(toolsSent) != expectedCount {
		t.Errorf("expected %d tools sent to LLM, got %d", expectedCount, len(toolsSent))
	}

	// Check virtual tools are present.
	names := make(map[string]bool)
	for _, tl := range toolsSent {
		names[tl.Name] = true
	}
	if !names["done"] {
		t.Error("expected 'done' virtual tool to be present")
	}
	if !names["return_to_author"] {
		t.Error("expected 'return_to_author' virtual tool to be present")
	}
}

func TestBuildSystemPrompt(t *testing.T) {
	issCtx := testIssueContext()
	prompt := buildSystemPrompt(issCtx)

	checks := []string{
		"autonomous coding agent",
		issCtx.Objective,
		issCtx.Context,
		"auth/token.go",
		"Do not change the public API",
	}
	for _, check := range checks {
		if !contains(prompt, check) {
			t.Errorf("expected prompt to contain %q", check)
		}
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && searchString(s, substr)
}

func searchString(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
