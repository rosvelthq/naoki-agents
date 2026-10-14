package hatsu

import (
	"strings"
	"testing"

	"naokiagents/service/core/ports/output"
)

func bigToolResult(id string, n int) output.LLMMessage {
	return output.LLMMessage{Role: toolResultRole(id), Content: strings.Repeat("x", n)}
}

func TestCompaction_BelowThresholdNoOp(t *testing.T) {
	s := &loopState{
		cfg: Config{CompactionThresholdTokens: 10_000, KeepRecentToolResults: 2},
		messages: []output.LLMMessage{
			{Role: output.LLMRoleSystem, Content: "sys"},
			bigToolResult("a", 100),
		},
	}
	s.compactIfNeeded()
	if len(s.messages[1].Content) != 100 {
		t.Errorf("content changed below threshold: %d", len(s.messages[1].Content))
	}
}

func TestCompaction_ElidesOldKeepsRecentAndStructure(t *testing.T) {
	s := &loopState{
		cfg: Config{CompactionThresholdTokens: 1_000, KeepRecentToolResults: 1},
		messages: []output.LLMMessage{
			{Role: output.LLMRoleSystem, Content: "sys"},
			{Role: output.LLMRoleAssistant, Content: "calling tools"},
			bigToolResult("old", 5_000),
			{Role: output.LLMRoleAssistant, Content: "more"},
			bigToolResult("recent", 5_000),
		},
	}
	s.compactIfNeeded()

	// Old tool result elided.
	if !strings.HasPrefix(s.messages[2].Content, elidedNotice) {
		t.Errorf("old tool result not elided: %q", s.messages[2].Content[:40])
	}
	// Recent tool result preserved.
	if len(s.messages[4].Content) != 5_000 {
		t.Errorf("recent tool result was elided: %d", len(s.messages[4].Content))
	}
	// Non-tool messages untouched, order preserved.
	if s.messages[0].Content != "sys" || s.messages[1].Content != "calling tools" || s.messages[3].Content != "more" {
		t.Error("non-tool messages were altered")
	}
}

func TestCompaction_PreservesLatestUpdatePlan(t *testing.T) {
	plan := bigToolResult("plan", 5_000)
	s := &loopState{
		cfg: Config{CompactionThresholdTokens: 1_000, KeepRecentToolResults: 0},
		messages: []output.LLMMessage{
			bigToolResult("old-plan", 5_000),
			{Role: output.LLMRoleAssistant, Content: "working"},
			bigToolResult("read-1", 5_000),
			bigToolResult("read-2", 5_000),
			plan,
		},
		latestUpdatePlanCallID: "plan",
	}
	s.compactIfNeeded()

	if !strings.HasPrefix(s.messages[0].Content, elidedNotice) {
		t.Errorf("old tool result should be elided: %q", s.messages[0].Content[:40])
	}
	if len(s.messages[4].Content) != 5_000 {
		t.Errorf("latest update_plan must stay intact: %d bytes", len(s.messages[4].Content))
	}
}

func TestCompaction_Idempotent(t *testing.T) {
	s := &loopState{
		cfg: Config{CompactionThresholdTokens: 1_000, KeepRecentToolResults: 0},
		messages: []output.LLMMessage{
			bigToolResult("a", 5_000),
			bigToolResult("b", 5_000),
		},
	}
	s.compactIfNeeded()
	first0, first1 := s.messages[0].Content, s.messages[1].Content
	// Still over threshold? No — elided content is tiny, so a second pass is a no-op.
	s.compactIfNeeded()
	if s.messages[0].Content != first0 || s.messages[1].Content != first1 {
		t.Error("second compaction mutated already-elided content")
	}
}

func TestCompaction_UsesReportedContextTokens(t *testing.T) {
	for _, tt := range []struct {
		name   string
		usage  output.LLMTokenUsage
		elided bool
	}{
		{
			name:   "below threshold",
			usage:  output.LLMTokenUsage{PromptTokens: 1, CacheReadTokens: 99_998},
			elided: false,
		},
		{
			name:   "cache tokens reach threshold",
			usage:  output.LLMTokenUsage{PromptTokens: 1, CacheReadTokens: 99_999},
			elided: true,
		},
		{
			name:   "cache creation tokens reach threshold",
			usage:  output.LLMTokenUsage{PromptTokens: 1, CacheCreationTokens: 99_999},
			elided: true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := &loopState{
				cfg: Config{CompactionThresholdTokens: 100_000, KeepRecentToolResults: 0},
				messages: []output.LLMMessage{
					bigToolResult("old", 5_000),
				},
			}
			s.recordContextUsage(tt.usage)
			s.compactIfNeeded()
			got := strings.HasPrefix(s.messages[0].Content, elidedNotice)
			if got != tt.elided {
				t.Fatalf("elided = %v, want %v", got, tt.elided)
			}
		})
	}
}

func TestCompaction_ContextWindowCapsThreshold(t *testing.T) {
	s := &loopState{
		cfg: Config{CompactionThresholdTokens: 100_000, KeepRecentToolResults: 0},
		llm: &fakeAgent{limits: output.ModelLimits{ContextWindow: 100_000}},
		messages: []output.LLMMessage{
			bigToolResult("old", 5_000),
		},
		hasContextUsage:   true,
		lastContextTokens: 80_000,
	}
	s.compactIfNeeded()
	if !strings.HasPrefix(s.messages[0].Content, elidedNotice) {
		t.Fatal("expected compaction at 80% of the context window")
	}
}

func TestConversationBytes_IncludesToolCallArguments(t *testing.T) {
	s := &loopState{messages: []output.LLMMessage{{
		Role: output.LLMRoleAssistant,
		ToolCalls: []output.LLMToolCall{{
			ID: "id", Name: "tool", Arguments: []byte(`{"path":"long-file-name"}`),
		}},
	}}}
	if got, want := s.conversationBytes(), len("id")+len("tool")+len(`{"path":"long-file-name"}`); got != want {
		t.Fatalf("conversationBytes = %d, want %d", got, want)
	}
}

func TestCompaction_ImageCountsFixedCostNotPayload(t *testing.T) {
	s := &loopState{
		cfg: Config{CompactionThresholdTokens: 10_000, KeepRecentToolResults: 0},
		messages: []output.LLMMessage{
			{Role: output.LLMRoleUser, Content: "look", ContentParts: []output.LLMContentPart{
				{Type: "image", MediaType: "image/png", ImageB64: strings.Repeat("A", 400_000)},
			}},
			bigToolResult("read", 2_000),
		},
	}
	s.compactIfNeeded()
	if len(s.messages[1].Content) != 2_000 {
		t.Fatalf("a screenshot alone must not trigger compaction: tool result now %d bytes", len(s.messages[1].Content))
	}
}
