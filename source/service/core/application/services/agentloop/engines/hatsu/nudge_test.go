package hatsu

import (
	"context"
	"strings"
	"testing"
)

func TestTokenNudge_FiresOnceAfterSoftThreshold(t *testing.T) {
	s := &loopState{tokenBudget: 1000, totalTokens: 800} // past 75%
	if err := s.tokenNudgeIfNeeded(context.Background()); err != nil {
		t.Fatalf("tokenNudgeIfNeeded: %v", err)
	}
	if len(s.messages) != 1 {
		t.Fatalf("expected 1 token nudge, got %d", len(s.messages))
	}
	if !strings.Contains(s.messages[0].Content, "token budget") {
		t.Errorf("nudge missing token-budget wording: %q", s.messages[0].Content)
	}
	if err := s.tokenNudgeIfNeeded(context.Background()); err != nil {
		t.Fatalf("tokenNudgeIfNeeded again: %v", err)
	}
	if len(s.messages) != 1 {
		t.Errorf("token nudge fired more than once: %d", len(s.messages))
	}
}

func TestTokenNudge_DisabledWithoutBudget(t *testing.T) {
	s := &loopState{tokenBudget: 0, totalTokens: 1_000_000}
	if err := s.tokenNudgeIfNeeded(context.Background()); err != nil {
		t.Fatalf("tokenNudgeIfNeeded: %v", err)
	}
	if len(s.messages) != 0 {
		t.Errorf("token nudge should be disabled when budget is 0, got %d", len(s.messages))
	}
}
