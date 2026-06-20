package hatsu

import (
	"strings"
	"testing"
	"time"
)

func TestDeadlineNudge_FiresOnceAfterSoftThreshold(t *testing.T) {
	s := &loopState{
		cfg:       Config{MaxWallClock: time.Hour},
		startedAt: time.Now().Add(-50 * time.Minute), // past 60% softDeadlineFraction of 1h
	}
	s.deadlineNudgeIfNeeded()
	if len(s.messages) != 1 {
		t.Fatalf("expected 1 nudge message, got %d", len(s.messages))
	}
	if !strings.Contains(s.messages[0].Content, "time budget") {
		t.Errorf("nudge missing time-budget wording: %q", s.messages[0].Content)
	}
	// Idempotent: must not fire again.
	s.deadlineNudgeIfNeeded()
	if len(s.messages) != 1 {
		t.Errorf("deadline nudge fired more than once: %d", len(s.messages))
	}
}

func TestDeadlineNudge_EscalatesToForceful(t *testing.T) {
	s := &loopState{
		cfg:       Config{MaxWallClock: time.Hour},
		startedAt: time.Now().Add(-55 * time.Minute), // past 85% of 1h
	}
	s.deadlineNudgeIfNeeded()
	if len(s.messages) != 1 {
		t.Fatalf("expected 1 forceful nudge, got %d", len(s.messages))
	}
	if !strings.Contains(s.messages[0].Content, "TIME IS ALMOST UP") {
		t.Errorf("expected forceful wording, got: %q", s.messages[0].Content)
	}
	// Both stages are now considered fired — no further messages.
	s.deadlineNudgeIfNeeded()
	if len(s.messages) != 1 {
		t.Errorf("forceful nudge fired more than once: %d", len(s.messages))
	}
}

func TestDeadlineNudge_QuietBeforeThreshold(t *testing.T) {
	s := &loopState{
		cfg:       Config{MaxWallClock: time.Hour},
		startedAt: time.Now().Add(-10 * time.Minute), // well under 60% softDeadlineFraction
	}
	s.deadlineNudgeIfNeeded()
	if len(s.messages) != 0 {
		t.Errorf("expected no early nudge, got %d", len(s.messages))
	}
}

func TestTokenNudge_FiresOnceAfterSoftThreshold(t *testing.T) {
	s := &loopState{tokenBudget: 1000, totalTokens: 800} // past 75%
	s.tokenNudgeIfNeeded()
	if len(s.messages) != 1 {
		t.Fatalf("expected 1 token nudge, got %d", len(s.messages))
	}
	if !strings.Contains(s.messages[0].Content, "token budget") {
		t.Errorf("nudge missing token-budget wording: %q", s.messages[0].Content)
	}
	s.tokenNudgeIfNeeded()
	if len(s.messages) != 1 {
		t.Errorf("token nudge fired more than once: %d", len(s.messages))
	}
}

func TestTokenNudge_DisabledWithoutBudget(t *testing.T) {
	s := &loopState{tokenBudget: 0, totalTokens: 1_000_000}
	s.tokenNudgeIfNeeded()
	if len(s.messages) != 0 {
		t.Errorf("token nudge should be disabled when budget is 0, got %d", len(s.messages))
	}
}
