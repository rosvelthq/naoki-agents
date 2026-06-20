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
		cfg: Config{CompactionThresholdBytes: 10_000, KeepRecentToolResults: 2},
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
		cfg: Config{CompactionThresholdBytes: 1_000, KeepRecentToolResults: 1},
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
		cfg: Config{CompactionThresholdBytes: 1_000, KeepRecentToolResults: 0},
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
		cfg: Config{CompactionThresholdBytes: 1_000, KeepRecentToolResults: 0},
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
