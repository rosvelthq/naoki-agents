package config

import (
	"testing"
	"time"
)

func TestLiveSessionsBudgets_Default(t *testing.T) {
	t.Setenv("INTERNAL__SESSIONS__MAX_MINUTES_TIMEOUT", "")
	t.Setenv("INTERNAL__SESSIONS__MAX_MINUTES_LEASE", "")

	wall, lease, err := LiveSessionsBudgets()
	if err != nil {
		t.Fatal(err)
	}
	if wall != time.Hour {
		t.Fatalf("wall = %s, want 1h", wall)
	}
	if lease != 65*time.Minute {
		t.Fatalf("lease = %s, want 65m", lease)
	}
}

func TestLiveChatBudgets_StaysShort(t *testing.T) {
	t.Setenv("INTERNAL__CHAT__MAX_MINUTES_TIMEOUT", "")
	t.Setenv("INTERNAL__CHAT__MAX_MINUTES_LEASE", "")

	wall, lease, err := LiveChatBudgets()
	if err != nil {
		t.Fatal(err)
	}
	if wall != 10*time.Minute || lease != 10*time.Minute {
		t.Fatalf("chat wall/lease = %s/%s, want 10m/10m", wall, lease)
	}
}

func TestLiveExecutionWallClock_Default(t *testing.T) {
	t.Setenv("PRESENTATION__WORKERS__EXECUTION__MAX_WALLCLOCK", "")

	d, err := LiveExecutionWallClock()
	if err != nil {
		t.Fatal(err)
	}
	if d != time.Hour {
		t.Fatalf("execution wall = %s, want 1h", d)
	}
}
