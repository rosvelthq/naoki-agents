package hatsu2

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"naokiagents/core/domain/issue"
	"naokiagents/core/domain/job"
	"naokiagents/core/domain/project"
	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
	"naokiagents/core/ports/output"
)

// --- Mocks ---

type mockContextManager struct {
	messages   []ports.LLMMessage
	tokensUsed int64
}

func (m *mockContextManager) AddMessage(msg ports.LLMMessage) { m.messages = append(m.messages, msg) }
func (m *mockContextManager) AddToolResult(msg ports.LLMMessage) {
	m.messages = append(m.messages, msg)
}
func (m *mockContextManager) RecordUsage(u ports.TokenUsage)  { m.tokensUsed = int64(u.TotalTokens) }
func (m *mockContextManager) Messages() []ports.LLMMessage    { return m.messages }
func (m *mockContextManager) ShouldCompact() bool             { return false }
func (m *mockContextManager) Compact(_ context.Context) error { return nil }
func (m *mockContextManager) TokensUsed() int64               { return m.tokensUsed }
func (m *mockContextManager) CompactionCount() int            { return 0 }

func testCMFactory(_ int64, _ ports.LLMOptions) output.ContextManager {
	return &mockContextManager{}
}

type mockLogger struct{}

func (m *mockLogger) Debug(string, ...ports.Field)      {}
func (m *mockLogger) Info(string, ...ports.Field)       {}
func (m *mockLogger) Warn(string, ...ports.Field)       {}
func (m *mockLogger) Error(string, ...ports.Field)      {}
func (m *mockLogger) WithJob(string) output.Logger      { return m }
func (m *mockLogger) WithPhase(job.Phase) output.Logger { return m }

type mockLLM struct {
	responses []ports.LLMResponse
	errors    []error // per-call errors (nil = success)
	callIdx   int
	calls     [][]ports.LLMMessage
}

func (m *mockLLM) SendMessage(_ context.Context, msgs []ports.LLMMessage, _ []tool.Tool, _ ports.LLMOptions) (ports.LLMResponse, error) {
	m.calls = append(m.calls, msgs)
	idx := m.callIdx
	m.callIdx++
	if idx < len(m.errors) && m.errors[idx] != nil {
		return ports.LLMResponse{}, m.errors[idx]
	}
	if idx >= len(m.responses) {
		return ports.LLMResponse{}, fmt.Errorf("no more mock responses (call %d)", idx)
	}
	return m.responses[idx], nil
}

func (m *mockLLM) ModelLimits(_ string) ports.ModelLimits {
	return ports.ModelLimits{ContextWindow: 128_000, MaxOutput: 8_192}
}

type smallContextLLM struct {
	*mockLLM
	window int
}

func (s *smallContextLLM) ModelLimits(_ string) ports.ModelLimits {
	return ports.ModelLimits{ContextWindow: s.window, MaxOutput: 100}
}

type mockToolProvider struct {
	tools   []tool.Tool
	results map[string]ports.ToolResult
	errors  map[string]error
	execN   atomic.Int64
}

func (m *mockToolProvider) ListTools() []tool.Tool { return m.tools }

func (m *mockToolProvider) Execute(_ context.Context, name string, _ json.RawMessage) (ports.ToolResult, error) {
	m.execN.Add(1)
	if err, ok := m.errors[name]; ok {
		return ports.ToolResult{}, err
	}
	if result, ok := m.results[name]; ok {
		return result, nil
	}
	return ports.ToolResult{Success: true, Output: "ok"}, nil
}

type mockWorkspace struct{}

func (m *mockWorkspace) CreateWorktree(context.Context, string, string, string) (string, error) {
	return "/tmp/wt", nil
}
func (m *mockWorkspace) CleanupWorktree(context.Context, string) error { return nil }
func (m *mockWorkspace) CreatePR(context.Context, string, string, string, string) (string, error) {
	return "", nil
}
func (m *mockWorkspace) CommitChanges(context.Context, string, string) error { return nil }

type mockJobQueue struct{}

func (m *mockJobQueue) Enqueue(context.Context, *job.Job) error   { return nil }
func (m *mockJobQueue) Dequeue(context.Context) (*job.Job, error) { return nil, nil }
func (m *mockJobQueue) Update(context.Context, *job.Job) error    { return nil }
func (m *mockJobQueue) GetByID(context.Context, string) (*job.Job, error) {
	return nil, nil
}
func (m *mockJobQueue) GetByIssueID(context.Context, string) (*job.Job, error) {
	return nil, nil
}
func (m *mockJobQueue) GetByIssueIDAndProject(context.Context, string, string) (*job.Job, error) {
	return nil, nil
}
func (m *mockJobQueue) ListByIssueID(context.Context, string) ([]*job.Job, error) { return nil, nil }
func (m *mockJobQueue) ListActive(context.Context) ([]*job.Job, error)            { return nil, nil }
func (m *mockJobQueue) ListSubJobs(context.Context, string) ([]*job.Job, error)   { return nil, nil }
func (m *mockJobQueue) ReclaimStale(context.Context, time.Duration) ([]string, error) {
	return nil, nil
}
func (m *mockJobQueue) Heartbeat(context.Context, string) error { return nil }

type blockingToolProvider struct{}

func (b *blockingToolProvider) ListTools() []tool.Tool { return nil }
func (b *blockingToolProvider) Execute(ctx context.Context, _ string, _ json.RawMessage) (ports.ToolResult, error) {
	<-ctx.Done()
	return ports.ToolResult{}, ctx.Err()
}

// --- Helpers ---

func newTestEngine(llm output.LLMClient) *Engine {
	cfg := DefaultConfig()
	// Speed up retry tests.
	cfg.LLMRetryBaseDelay = 1 * time.Millisecond
	cfg.LLMRetryMaxDelay = 10 * time.Millisecond
	cfg.MaxLLMRetries = 2
	cfg.OverallTimeout = 0 // let tests control their own context
	return New(llm, &mockWorkspace{}, &mockJobQueue{}, &mockLogger{}, cfg, testCMFactory)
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

func regularToolCall(name, id string) ports.LLMToolCall {
	args, _ := json.Marshal(map[string]string{"path": "foo.go"})
	return ports.LLMToolCall{ID: id, Name: name, Arguments: args}
}

func readOnlyTools() []tool.Tool {
	return []tool.Tool{
		{Name: "read_file", Description: "Read a file", ReadOnly: true},
		{Name: "search_files", Description: "Search", ReadOnly: true},
	}
}

// --- Tests ---

func TestNewEngine_Defaults(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.MaxLLMRetries != 10 {
		t.Errorf("MaxLLMRetries = %d, want 10", cfg.MaxLLMRetries)
	}
	if cfg.MaxConcurrentTools != 10 {
		t.Errorf("MaxConcurrentTools = %d", cfg.MaxConcurrentTools)
	}
	if cfg.LLMRetryBaseDelay != 500*time.Millisecond {
		t.Errorf("LLMRetryBaseDelay = %v", cfg.LLMRetryBaseDelay)
	}
}

func TestNewEngine_CustomConfig(t *testing.T) {
	cfg := DefaultConfig()
	cfg.StallThreshold = 5
	e := New(&mockLLM{}, &mockWorkspace{}, &mockJobQueue{}, &mockLogger{}, cfg, testCMFactory)
	if e.config.StallThreshold != 5 {
		t.Error("custom config not applied")
	}
}

func TestRun_SimpleCompletion(t *testing.T) {
	llm := &mockLLM{responses: []ports.LLMResponse{
		{FinishReason: ports.FinishToolCalls, ToolCalls: []ports.LLMToolCall{doneToolCall("Fixed it")}, Usage: ports.TokenUsage{TotalTokens: 100}},
	}}
	result, err := newTestEngine(llm).Run(context.Background(), newRunningJob(), testIssueContext(), &mockToolProvider{})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if result.Status != job.StatusCompleted {
		t.Errorf("got %v", result.Status)
	}
}

func TestRun_ReturnToAuthor(t *testing.T) {
	llm := &mockLLM{responses: []ports.LLMResponse{
		{FinishReason: ports.FinishToolCalls, ToolCalls: []ports.LLMToolCall{returnToolCall("Need more details")}, Usage: ports.TokenUsage{TotalTokens: 50}},
	}}
	result, err := newTestEngine(llm).Run(context.Background(), newRunningJob(), testIssueContext(), &mockToolProvider{})
	if err != ports.ErrIssueReturned {
		t.Fatalf("expected ErrIssueReturned, got %v", err)
	}
	if result.Status != job.StatusReturned {
		t.Errorf("got %v", result.Status)
	}
}

func TestRun_ImplicitDone_NoToolCalls(t *testing.T) {
	// The loop ends when the model stops without requesting tools.
	llm := &mockLLM{responses: []ports.LLMResponse{
		{FinishReason: ports.FinishStop, Content: "All done.", Usage: ports.TokenUsage{TotalTokens: 80}},
	}}
	result, err := newTestEngine(llm).Run(context.Background(), newRunningJob(), testIssueContext(), &mockToolProvider{})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if result.Status != job.StatusCompleted {
		t.Errorf("got %v", result.Status)
	}
}

func TestRun_MultiIterationThenDone(t *testing.T) {
	// Loop continues as long as LLM returns tool calls, stops when it calls done.
	llm := &mockLLM{responses: []ports.LLMResponse{
		{FinishReason: ports.FinishToolCalls, ToolCalls: []ports.LLMToolCall{regularToolCall("read_file", "c1")}, Usage: ports.TokenUsage{TotalTokens: 30}},
		{FinishReason: ports.FinishToolCalls, ToolCalls: []ports.LLMToolCall{regularToolCall("read_file", "c2")}, Usage: ports.TokenUsage{TotalTokens: 30}},
		{FinishReason: ports.FinishToolCalls, ToolCalls: []ports.LLMToolCall{doneToolCall("done")}, Usage: ports.TokenUsage{TotalTokens: 30}},
	}}
	tp := &mockToolProvider{results: map[string]ports.ToolResult{"read_file": {Success: true, Output: "ok"}}}
	result, err := newTestEngine(llm).Run(context.Background(), newRunningJob(), testIssueContext(), tp)
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if result.Status != job.StatusCompleted {
		t.Errorf("got %v", result.Status)
	}
	if result.TokensUsed != 90 {
		t.Errorf("tokens = %d, want 90", result.TokensUsed)
	}
}

func TestRun_OverallTimeout(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	llm := &mockLLM{responses: []ports.LLMResponse{
		{FinishReason: ports.FinishStop, Usage: ports.TokenUsage{TotalTokens: 10}},
	}}
	result, err := newTestEngine(llm).Run(ctx, newRunningJob(), testIssueContext(), &mockToolProvider{})
	if err == nil {
		t.Fatal("expected error")
	}
	if result.Status != job.StatusFailed {
		t.Errorf("got %v", result.Status)
	}
}

func TestRun_TokenBudgetExhausted(t *testing.T) {
	llm := &mockLLM{responses: []ports.LLMResponse{
		{FinishReason: ports.FinishToolCalls, ToolCalls: []ports.LLMToolCall{regularToolCall("read_file", "c1")}, Usage: ports.TokenUsage{TotalTokens: 200}},
	}}
	smallLLM := &smallContextLLM{mockLLM: llm, window: 100}
	tp := &mockToolProvider{results: map[string]ports.ToolResult{"read_file": {Success: true, Output: "ok"}}}
	e := newTestEngine(smallLLM)
	result, err := e.Run(context.Background(), newRunningJob(), testIssueContext(), tp)
	if err == nil {
		t.Fatal("expected error")
	}
	if result.Status != job.StatusFailed {
		t.Errorf("got %v", result.Status)
	}
}

func TestRun_LLMRetry_Success(t *testing.T) {
	llm := &mockLLM{
		responses: []ports.LLMResponse{
			{}, // placeholder for error slot
			{FinishReason: ports.FinishToolCalls, ToolCalls: []ports.LLMToolCall{doneToolCall("done")}, Usage: ports.TokenUsage{TotalTokens: 50}},
		},
		errors: []error{fmt.Errorf("server error 500"), nil},
	}
	result, err := newTestEngine(llm).Run(context.Background(), newRunningJob(), testIssueContext(), &mockToolProvider{})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if result.Status != job.StatusCompleted {
		t.Errorf("got %v", result.Status)
	}
}

func TestRun_LLMRetry_Exhausted(t *testing.T) {
	llm := &mockLLM{
		errors: []error{
			fmt.Errorf("server error 500"),
			fmt.Errorf("server error 502"),
			fmt.Errorf("server error 503"),
		},
	}
	result, err := newTestEngine(llm).Run(context.Background(), newRunningJob(), testIssueContext(), &mockToolProvider{})
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "attempts") {
		t.Errorf("expected retry exhaustion, got: %v", err)
	}
	if result.Status != job.StatusFailed {
		t.Errorf("got %v", result.Status)
	}
}

func TestRun_LLMRetry_NonRetryable(t *testing.T) {
	llm := &mockLLM{errors: []error{fmt.Errorf("401 unauthorized")}}
	_, err := newTestEngine(llm).Run(context.Background(), newRunningJob(), testIssueContext(), &mockToolProvider{})
	if err == nil {
		t.Fatal("expected error")
	}
	if strings.Contains(err.Error(), "attempts") {
		t.Error("should not have retried a 401")
	}
}

func TestExecuteBatch_SingleTool(t *testing.T) {
	e := newTestEngine(&mockLLM{})
	tp := &mockToolProvider{results: map[string]ports.ToolResult{"read_file": {Success: true, Output: "content"}}}
	calls := []ports.LLMToolCall{regularToolCall("read_file", "c1")}
	results := e.executeBatch(context.Background(), calls, readOnlyTools(), tp, make(map[failureKey]int))
	if len(results) != 1 || results[0].content != "content" {
		t.Errorf("unexpected: %+v", results)
	}
}

func TestExecuteBatch_ReadOnlyConcurrent(t *testing.T) {
	tp := &mockToolProvider{results: map[string]ports.ToolResult{
		"read_file":    {Success: true, Output: "file"},
		"search_files": {Success: true, Output: "found"},
	}}
	e := newTestEngine(&mockLLM{})
	calls := []ports.LLMToolCall{
		regularToolCall("read_file", "c1"),
		regularToolCall("search_files", "c2"),
	}
	results := e.executeBatch(context.Background(), calls, readOnlyTools(), tp, make(map[failureKey]int))
	if len(results) != 2 {
		t.Fatalf("expected 2, got %d", len(results))
	}
}

func TestExecuteBatch_MixedForcesSerial(t *testing.T) {
	tools := []tool.Tool{
		{Name: "read_file", ReadOnly: true},
		{Name: "write_file", ReadOnly: false},
	}
	tp := &mockToolProvider{results: map[string]ports.ToolResult{
		"read_file": {Success: true, Output: "ok"}, "write_file": {Success: true, Output: "ok"},
	}}
	e := newTestEngine(&mockLLM{})
	calls := []ports.LLMToolCall{regularToolCall("read_file", "c1"), regularToolCall("write_file", "c2")}
	results := e.executeBatch(context.Background(), calls, tools, tp, make(map[failureKey]int))
	if len(results) != 2 {
		t.Fatalf("expected 2, got %d", len(results))
	}
}

func TestExecuteBatch_ResultOrdering(t *testing.T) {
	tp := &mockToolProvider{results: map[string]ports.ToolResult{
		"read_file":    {Success: true, Output: "first"},
		"search_files": {Success: true, Output: "second"},
	}}
	e := newTestEngine(&mockLLM{})
	calls := []ports.LLMToolCall{regularToolCall("read_file", "c1"), regularToolCall("search_files", "c2")}
	results := e.executeBatch(context.Background(), calls, readOnlyTools(), tp, make(map[failureKey]int))
	if results[0].content != "first" || results[1].content != "second" {
		t.Errorf("order mismatch: %v, %v", results[0].content, results[1].content)
	}
}

func TestExecuteBatch_ToolTimeout(t *testing.T) {
	cfg := DefaultConfig()
	cfg.ToolTimeout = 10 * time.Millisecond
	cfg.LLMRetryBaseDelay = 1 * time.Millisecond
	e := New(&mockLLM{}, &mockWorkspace{}, &mockJobQueue{}, &mockLogger{}, cfg, testCMFactory)
	calls := []ports.LLMToolCall{regularToolCall("read_file", "c1")}
	results := e.executeBatch(context.Background(), calls, readOnlyTools(), &blockingToolProvider{}, make(map[failureKey]int))
	if len(results) != 1 || !strings.Contains(results[0].content, "Error") {
		t.Errorf("expected error for timeout, got: %+v", results)
	}
}

func TestStallDetector_NoStall(t *testing.T) {
	sd := newStallDetector(3, 5)
	for i := 0; i < 5; i++ {
		args, _ := json.Marshal(map[string]string{"path": fmt.Sprintf("file%d.go", i)})
		st := sd.Record([]ports.LLMToolCall{{ID: "c", Name: "read_file", Arguments: args}})
		if st != StallNone {
			t.Errorf("unexpected stall at %d", i)
		}
	}
}

func TestStallDetector_SpinningDetected(t *testing.T) {
	sd := newStallDetector(3, 5)
	call := []ports.LLMToolCall{regularToolCall("read_file", "c1")}
	var lastSt StallType
	for i := 0; i < 4; i++ {
		lastSt = sd.Record(call)
	}
	if lastSt != StallSpinning {
		t.Errorf("expected StallSpinning, got %v", lastSt)
	}
}

func TestStallDetector_NoProgressDetected(t *testing.T) {
	sd := newStallDetector(10, 3)
	call := []ports.LLMToolCall{regularToolCall("read_file", "c1")}
	var lastSt StallType
	for i := 0; i < 4; i++ {
		lastSt = sd.Record(call)
		sd.lastHash = fmt.Sprintf("different-%d", i)
		sd.consecutiveSame = 0
	}
	if lastSt != StallNoProgress {
		t.Errorf("expected StallNoProgress, got %v", lastSt)
	}
}

func TestStallDetector_NudgeEscalation(t *testing.T) {
	sd := newStallDetector(3, 5)
	sd.stallCount = 1
	m1 := sd.NudgeMessage()
	sd.stallCount = 2
	m2 := sd.NudgeMessage()
	sd.stallCount = 3
	m3 := sd.NudgeMessage()
	if m1 == m2 || m2 == m3 {
		t.Errorf("nudge should escalate: %q / %q / %q", m1, m2, m3)
	}
}

func TestStallDetector_ResetOnNewCall(t *testing.T) {
	sd := newStallDetector(3, 5)
	call := []ports.LLMToolCall{regularToolCall("read_file", "c1")}
	sd.Record(call)
	sd.Record(call)
	args, _ := json.Marshal(map[string]string{"path": "other.go"})
	sd.Record([]ports.LLMToolCall{{ID: "c2", Name: "read_file", Arguments: args}})
	if sd.consecutiveSame != 1 {
		t.Errorf("expected reset, got %d", sd.consecutiveSame)
	}
}

func TestBuildSystemPrompt_IncludesDirectives(t *testing.T) {
	directives := []project.Directive{
		{Kind: project.DirectiveKindRule, Name: "No tabs", Description: "Use spaces", Content: "Always 4 spaces"},
	}
	prompt := buildSystemPrompt(testIssueContext(), directives)
	if !strings.Contains(prompt, "No tabs") || !strings.Contains(prompt, "Always 4 spaces") {
		t.Error("expected directives in prompt")
	}
}

func TestBuildSystemPrompt_BudgetHint(t *testing.T) {
	hint := budgetHint(80_000, 128_000)
	if !strings.Contains(hint, "48000") {
		t.Errorf("expected remaining in hint, got: %s", hint)
	}
}

func TestFailureKey_PreventsRepeat(t *testing.T) {
	failCall := regularToolCall("write_file", "c1")
	llm := &mockLLM{responses: []ports.LLMResponse{
		{FinishReason: ports.FinishToolCalls, ToolCalls: []ports.LLMToolCall{failCall}, Usage: ports.TokenUsage{TotalTokens: 30}},
		{FinishReason: ports.FinishToolCalls, ToolCalls: []ports.LLMToolCall{failCall}, Usage: ports.TokenUsage{TotalTokens: 30}},
		{FinishReason: ports.FinishToolCalls, ToolCalls: []ports.LLMToolCall{failCall}, Usage: ports.TokenUsage{TotalTokens: 30}},
	}}
	tp := &mockToolProvider{errors: map[string]error{"write_file": fmt.Errorf("permission denied")}}
	result, err := newTestEngine(llm).Run(context.Background(), newRunningJob(), testIssueContext(), tp)
	if err == nil {
		t.Fatal("expected error")
	}
	if result.Status != job.StatusFailed {
		t.Errorf("got %v", result.Status)
	}
}

func TestErrorTruncation(t *testing.T) {
	bigErr := strings.Repeat("x", 20_000)
	tp := &mockToolProvider{errors: map[string]error{"read_file": fmt.Errorf("%s", bigErr)}}
	e := newTestEngine(&mockLLM{})
	result := e.executeSingleTool(context.Background(), tp, regularToolCall("read_file", "c1"), make(map[failureKey]int))
	if len(result.content) > 15_000 {
		t.Errorf("error not truncated: %d chars", len(result.content))
	}
}

func TestOutputTruncation(t *testing.T) {
	bigOutput := strings.Repeat("x", 50_000)
	tp := &mockToolProvider{results: map[string]ports.ToolResult{"read_file": {Success: true, Output: bigOutput}}}
	e := newTestEngine(&mockLLM{})
	result := e.executeSingleTool(context.Background(), tp, regularToolCall("read_file", "c1"), make(map[failureKey]int))
	if len(result.content) > 35_000 {
		t.Errorf("output not truncated: %d chars", len(result.content))
	}
}

func TestIsRetryable(t *testing.T) {
	cases := []struct {
		err  string
		want bool
	}{
		{"server error 500", true},
		{"429 rate limit exceeded", true},
		{"connection reset by peer", true},
		{"timeout exceeded", true},
		{"408 request timeout", true},
		{"overloaded", true},
		{"401 unauthorized", false},
		{"400 bad request", false},
		{"invalid model name", false},
	}
	for _, tc := range cases {
		got := isRetryable(fmt.Errorf("%s", tc.err))
		if got != tc.want {
			t.Errorf("isRetryable(%q) = %v, want %v", tc.err, got, tc.want)
		}
	}
}
