package contextmanager

import (
	"context"
	"errors"
	"strings"
	"testing"

	"naokiagents/core/domain/tool"
	"naokiagents/core/ports"
)

// mockLLM is a simple mock for tests.
type mockLLM struct {
	responses []ports.LLMResponse
	callIdx   int
	lastMsgs  []ports.LLMMessage
	err       error
}

func (m *mockLLM) SendMessage(_ context.Context, msgs []ports.LLMMessage, _ []tool.Tool, _ ports.LLMOptions) (ports.LLMResponse, error) {
	m.lastMsgs = msgs
	if m.err != nil {
		return ports.LLMResponse{}, m.err
	}
	if m.callIdx >= len(m.responses) {
		return ports.LLMResponse{Content: "default summary", FinishReason: ports.FinishStop}, nil
	}
	r := m.responses[m.callIdx]
	m.callIdx++
	return r, nil
}

func (m *mockLLM) ModelLimits(_ string) ports.ModelLimits {
	return ports.ModelLimits{ContextWindow: 128_000, MaxOutput: 8_192}
}

func newTestManager(llm ports.LLMClient, budget int64, keepRecent, maxMsg, maxCompactions int) *Manager {
	return NewManager(llm, Config{
		KeepRecentN:     keepRecent,
		MaxMessages:     maxMsg,
		TokenBudget:     budget,
		SoftBudgetRatio: 0.80,
		MaxCompactions:  maxCompactions,
	}, ports.LLMOptions{})
}

func TestShouldCompact_BelowBudget(t *testing.T) {
	mgr := newTestManager(&mockLLM{}, 100_000, 6, 50, 3)
	mgr.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "hello"})
	mgr.AddMessage(ports.LLMMessage{Role: ports.RoleAssistant, Content: "hi"})

	if mgr.ShouldCompact() {
		t.Error("should not compact below budget")
	}
}

func TestShouldCompact_AboveSoftBudget(t *testing.T) {
	mgr := newTestManager(&mockLLM{}, 100, 6, 50, 3)
	// Record usage that exceeds soft budget (80% of 100 = 80)
	mgr.RecordUsage(ports.TokenUsage{TotalTokens: 85})

	if !mgr.ShouldCompact() {
		t.Error("should compact when above soft budget")
	}
}

func TestShouldCompact_MaxMessagesExceeded(t *testing.T) {
	mgr := newTestManager(&mockLLM{}, 100_000, 6, 5, 3)
	for i := 0; i < 6; i++ {
		mgr.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "msg"})
	}

	if !mgr.ShouldCompact() {
		t.Error("should compact when message count exceeds MaxMessages")
	}
}

func TestCompact_ReducesMessages(t *testing.T) {
	llm := &mockLLM{
		responses: []ports.LLMResponse{
			{Content: "summary of older messages", FinishReason: ports.FinishStop},
		},
	}
	mgr := newTestManager(llm, 100_000, 3, 50, 3)

	for i := 0; i < 8; i++ {
		mgr.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "message"})
	}

	err := mgr.Compact(context.Background())
	if err != nil {
		t.Fatalf("Compact() error: %v", err)
	}

	msgs := mgr.Messages()
	// 1 summary + 3 recent = 4
	if len(msgs) != 4 {
		t.Errorf("expected 4 messages, got %d", len(msgs))
	}
	if msgs[0].Role != ports.RoleAssistant {
		t.Errorf("first message should be summary (assistant), got %s", msgs[0].Role)
	}
}

func TestCompact_RecentSurvive(t *testing.T) {
	llm := &mockLLM{
		responses: []ports.LLMResponse{
			{Content: "summarized", FinishReason: ports.FinishStop},
		},
	}
	mgr := newTestManager(llm, 100_000, 3, 50, 3)

	mgr.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "old1"})
	mgr.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "old2"})
	mgr.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "recent1"})
	mgr.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "recent2"})
	mgr.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "recent3"})

	if err := mgr.Compact(context.Background()); err != nil {
		t.Fatal(err)
	}

	msgs := mgr.Messages()
	if len(msgs) != 4 { // summary + 3 recent
		t.Fatalf("expected 4, got %d", len(msgs))
	}
	if msgs[1].Content != "recent1" || msgs[2].Content != "recent2" || msgs[3].Content != "recent3" {
		t.Error("recent messages not preserved")
	}
}

func TestCompact_ArtifactsIncludedInSummary(t *testing.T) {
	llm := &mockLLM{
		responses: []ports.LLMResponse{
			{Content: "summarized including tool output", FinishReason: ports.FinishStop},
		},
	}
	mgr := newTestManager(llm, 100_000, 2, 50, 3)

	mgr.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "old1"})
	mgr.AddToolResult(ports.LLMMessage{Role: ports.RoleTool, Content: "tool output", ToolCallID: "tc1"})
	mgr.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "old3"})
	mgr.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "recent1"})
	mgr.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "recent2"})

	if err := mgr.Compact(context.Background()); err != nil {
		t.Fatal(err)
	}

	msgs := mgr.Messages()
	// summary + 2 recent = 3 (no orphaned tool messages preserved)
	if len(msgs) != 3 {
		t.Errorf("expected 3 messages (summary + 2 recent), got %d", len(msgs))
	}
	// Verify the summary prompt included the tool output.
	sentPrompt := llm.lastMsgs[0].Content
	if !strings.Contains(sentPrompt, "tool output") {
		t.Error("tool output should be included in the summary prompt")
	}
}

func TestCompact_OrphanToolMessagesDropped(t *testing.T) {
	// When the keep-recent boundary splits a tool-call turn, the leading
	// tool-result messages in the recent set are orphaned and must be dropped.
	llm := &mockLLM{
		responses: []ports.LLMResponse{
			{Content: "summarized", FinishReason: ports.FinishStop},
		},
	}
	mgr := newTestManager(llm, 100_000, 3, 50, 3)

	mgr.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "old1"})
	mgr.AddMessage(ports.LLMMessage{Role: ports.RoleAssistant, Content: "calling tools"})
	// These tool results land in the recent set but their parent assistant
	// message is in the older set — they are orphans.
	mgr.AddToolResult(ports.LLMMessage{Role: ports.RoleTool, Content: "result1", ToolCallID: "tc1"})
	mgr.AddToolResult(ports.LLMMessage{Role: ports.RoleTool, Content: "result2", ToolCallID: "tc2"})
	mgr.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "recent"})

	if err := mgr.Compact(context.Background()); err != nil {
		t.Fatal(err)
	}

	msgs := mgr.Messages()
	for _, msg := range msgs {
		if msg.Role == ports.RoleTool {
			t.Errorf("orphaned tool message should have been dropped: %+v", msg)
		}
	}
}

func TestCompactionCount_Increments(t *testing.T) {
	llm := &mockLLM{}
	mgr := newTestManager(llm, 100_000, 2, 50, 3)

	for i := 0; i < 5; i++ {
		mgr.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "msg"})
	}

	if mgr.CompactionCount() != 0 {
		t.Error("initial compaction count should be 0")
	}

	_ = mgr.Compact(context.Background())
	if mgr.CompactionCount() != 1 {
		t.Errorf("expected count 1, got %d", mgr.CompactionCount())
	}
}

func TestMaxCompactions_StopsFurtherCompaction(t *testing.T) {
	llm := &mockLLM{}
	mgr := newTestManager(llm, 100, 2, 50, 1) // maxCompactions=1

	for i := 0; i < 5; i++ {
		mgr.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "msg"})
	}

	_ = mgr.Compact(context.Background())
	mgr.RecordUsage(ports.TokenUsage{TotalTokens: 90}) // above soft budget

	if mgr.ShouldCompact() {
		t.Error("should not compact after reaching MaxCompactions")
	}
}

func TestRecordUsage_OverwritesEstimate(t *testing.T) {
	mgr := newTestManager(&mockLLM{}, 100_000, 6, 50, 3)
	mgr.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "some text here"})

	before := mgr.TokensUsed()
	if before == 0 {
		t.Error("fallback estimate should be > 0")
	}

	mgr.RecordUsage(ports.TokenUsage{TotalTokens: 42})
	if mgr.TokensUsed() != 42 {
		t.Errorf("expected 42, got %d", mgr.TokensUsed())
	}
}

func TestCompact_LLMError_LeavesHistoryUntouched(t *testing.T) {
	llm := &mockLLM{err: errors.New("llm failed")}
	mgr := newTestManager(llm, 100_000, 2, 50, 3)

	for i := 0; i < 5; i++ {
		mgr.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "msg"})
	}

	msgsBefore := len(mgr.Messages())
	err := mgr.Compact(context.Background())
	if err == nil {
		t.Error("expected error from LLM failure")
	}

	msgsAfter := len(mgr.Messages())
	if msgsAfter != msgsBefore {
		t.Errorf("history should be unchanged: before=%d, after=%d", msgsBefore, msgsAfter)
	}
	if mgr.CompactionCount() != 0 {
		t.Error("compaction count should not increment on failure")
	}
}

func TestCompact_EmptyConversation(t *testing.T) {
	llm := &mockLLM{}
	mgr := newTestManager(llm, 100_000, 6, 50, 3)

	err := mgr.Compact(context.Background())
	if err != nil {
		t.Errorf("compact on empty: %v", err)
	}
	if mgr.CompactionCount() != 0 {
		t.Error("should not count empty compaction")
	}
}

func TestCompact_AllRecent_NoOp(t *testing.T) {
	llm := &mockLLM{}
	mgr := newTestManager(llm, 100_000, 10, 50, 3)

	for i := 0; i < 5; i++ {
		mgr.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "msg"})
	}

	err := mgr.Compact(context.Background())
	if err != nil {
		t.Errorf("compact all-recent: %v", err)
	}
	if mgr.CompactionCount() != 0 {
		t.Error("should not count no-op compaction")
	}
	if len(mgr.Messages()) != 5 {
		t.Errorf("messages should be unchanged: got %d", len(mgr.Messages()))
	}
}

func TestSystemMessage_TokensCounted(t *testing.T) {
	mgr := newTestManager(&mockLLM{}, 100_000, 6, 50, 3)
	mgr.AddMessage(ports.LLMMessage{Role: ports.RoleSystem, Content: "You are a helpful assistant."})

	if mgr.TokensUsed() == 0 {
		t.Error("system message tokens should be counted in initial estimate")
	}
}

func TestSystemMessage_Preserved(t *testing.T) {
	mgr := newTestManager(&mockLLM{}, 100_000, 6, 50, 3)
	mgr.AddMessage(ports.LLMMessage{Role: ports.RoleSystem, Content: "system prompt"})
	mgr.AddMessage(ports.LLMMessage{Role: ports.RoleUser, Content: "hello"})

	msgs := mgr.Messages()
	if len(msgs) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(msgs))
	}
	if msgs[0].Role != ports.RoleSystem || msgs[0].Content != "system prompt" {
		t.Error("system message not returned first")
	}
}
